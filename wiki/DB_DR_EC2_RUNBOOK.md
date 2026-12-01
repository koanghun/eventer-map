# 🚑 NAS 장애 시 EC2 임시 DB 전환 절차서 (콜드 스탠바이)

자택 NAS(또는 자택 회선·전원)가 **오래 복구되지 않을 때**, S3에 있는 WAL-G 백업으로 AWS EC2에 운영 DB를 되살리고 Lambda를 그쪽으로 돌리는 절차입니다. 평소에는 EC2가 없으므로 **대기 비용은 $0**입니다.

| 항목 | 값 |
| :--- | :--- |
| 목표 복구 시간 (RTO) | 30~45분 (EC2 기동 5분 + 복원·WAL 재생 5~15분 + Lambda 재배포 5~10분 + 확인) |
| 데이터 손실 (RPO) | **최대 5분** (`archive_timeout=300`). 장애 직전 아직 S3에 올라가지 못한 WAL은 EC2에 없습니다 |
| 전환 중 비용 | t3.small + gp3 20 GB + 공인 IPv4 ≈ **하루 $0.85** (월 환산 약 $26) |
| 쓰지 않는 경우 | 데이터 오삭제·잘못된 마이그레이션 → NAS에서 시점 복구([AWS 배포 가이드 §4.5](./AWS_DEPLOYMENT_GUIDE.md#45-db-백업복구-운영-nas--s3)) |

---

## 1. 전체 흐름

```mermaid
flowchart LR
    subgraph Normal["평상시"]
        L1["Lambda"] -->|"TLS (DB 포트)"| N1[("NAS PostgreSQL<br/>타임라인 1")]
        N1 -->|"wal-push"| P1[("S3 WAL 버킷<br/>eventer/")]
    end
    subgraph DR["장애 중 (이 문서 §4)"]
        P2[("S3 eventer/")] -->|"backup-fetch + wal-fetch<br/>(읽기 전용)"| E[("EC2 PostgreSQL<br/>타임라인 2")]
        L2["Lambda"] -->|"TLS (DB 포트)"| E
        E -->|"wal-push"| D[("S3 eventer-dr-…/")]
    end
    subgraph Back["복귀 (이 문서 §6)"]
        D2[("S3 eventer-dr-…/")] -->|"backup-fetch + wal-fetch"| N3[("NAS PostgreSQL<br/>타임라인 3")]
        L3["Lambda"] --> N3
        N3 -->|"wal-push"| P3[("S3 eventer/")]
    end
    Normal ==> DR ==> Back
```

**핵심 원칙**
- EC2는 운영 WAL 경로(`eventer/`)를 **읽기만** 합니다. 장애 중 생기는 WAL은 별도 경로 `eventer-dr-<시각>/`에 쌓여 운영 이력이 섞이지 않습니다(IAM 역할로 강제).
- 물리 복제(WAL-G)로 옮기므로 사용자·비밀번호·`pg_hba.conf`·SSL 인증서까지 그대로 따라옵니다. **DB URL은 호스트만 바뀝니다.**
- 복귀도 같은 방식(EC2의 WAL → NAS)이라, NAS 디스크가 통째로 망가진 경우에도 같은 절차로 돌아올 수 있습니다.

---

## 2. 사전 준비 (평소에 한 번)

- [ ] **DR 역할 배포**: `make setup-db-backup` — `eventer-map-db-backup` 스택에 `eventer-map-db-dr-restore` 역할·인스턴스 프로파일이 추가됩니다([`backend/db-backup.yaml`](../backend/db-backup.yaml)). 비용 없음.
  - 권한: WAL·덤프 버킷 **읽기**, `eventer-dr-*` 경로에만 **쓰기**, 삭제 불가, SSM Session Manager 접속(SSH 키·22번 포트 불필요).
- [ ] **비밀번호 관리자 확인**: `WALG_LIBSODIUM_KEY`, 운영 DB URL(사용자·비밀번호·DB 이름). NAS가 죽으면 여기 말고는 구할 곳이 없습니다.
- [ ] **개발 PC 도구**: AWS CLI v2, `gh`(로그인 상태), 이 저장소. EC2 접속은 AWS 콘솔의 *EC2 → 연결 → Session Manager*(브라우저)로 충분하고, 터미널에서 하려면 `session-manager-plugin`을 설치합니다.
- [ ] **현재 사용 중인 GitHub Secret 확인**: `gh secret list | grep DATABASE_URL` — `PROD_DATABASE_URL`이 있으면 그 값이 우선입니다. 복귀 때 되돌려야 하므로 기록해 둡니다.
- [ ] **리허설**: 분기 1회 §8의 방법으로 §4.1~4.5만 실제로 돌려봅니다.

---

## 3. 전환 여부 판단

아래가 **모두** 맞으면 전환합니다. 하나라도 아니면 NAS 복구를 기다립니다.

1. 외부에서 DB에 닿지 않는다: 서비스 오류 + `nc -vz <NAS DDNS> $DB_PORT` 실패 (가능하면 휴대폰 LTE 등 다른 회선에서도 확인).
2. 원인이 1시간 안에 해결될 가망이 없다 (장기 정전, 회선 장애, NAS 하드웨어 고장, 자택 부재 등).
3. 마지막 5분 이내의 쓰기를 잃어도 된다. NAS가 살아 있고 회선만 끊긴 경우 그 쓰기는 **NAS에만 남고, 복귀 시 버려집니다**(§6에서 EC2 데이터로 덮어씀).

**장애 기록 시작**: 발견 시각, 판단 근거, 아래 `DR_ID`를 메모합니다.

---

## 4. 전환 절차

### 4.1. 변수 준비 (개발 PC)
```bash
export AWS_REGION=ap-northeast-1
out() { aws cloudformation describe-stacks --stack-name eventer-map-db-backup --region $AWS_REGION \
  --query "Stacks[0].Outputs[?OutputKey=='$1'].OutputValue" --output text; }
WAL=$(out WalBucketName); PROFILE=$(out DrInstanceProfileName)
DR_ID=eventer-dr-$(date -u +%Y%m%d%H%M)
DB_PORT=<운영 DB 포트>                             # 비밀번호 관리자에 기록된 값
echo "WAL=$WAL PROFILE=$PROFILE DR_ID=$DR_ID"     # 장애 기록에 남김 (복귀 때 필요)
```
`PROFILE`이 비어 있으면 §2의 `make setup-db-backup`이 안 된 것입니다. 지금 실행합니다.

### 4.2. 보안 그룹 + EC2 기동 (개발 PC, 저장소 루트에서)
```bash
VPC=$(aws ec2 describe-vpcs --filters Name=isDefault,Values=true --query 'Vpcs[0].VpcId' --output text)
SG=$(aws ec2 create-security-group --group-name eventer-db-dr --vpc-id $VPC \
  --description "eventer-map temporary DB (DR)" --query GroupId --output text)
# Lambda는 VPC 밖이라 IP가 고정되지 않음 → NAS와 같은 노출 수준(hostssl + scram)으로 전체 허용
aws ec2 authorize-security-group-ingress --group-id $SG --protocol tcp --port $DB_PORT --cidr 0.0.0.0/0

# user-data: Docker 설치 + 저장소의 Dockerfile 그대로 이미지 빌드 (postgres:18 + WAL-G, amd64)
UD=$(mktemp)
{ echo '#!/bin/bash'; echo 'set -eux'
  echo 'dnf install -y docker cronie && systemctl enable --now docker crond'
  echo 'mkdir -p /opt/eventer-pg'
  echo "cat > /opt/eventer-pg/Dockerfile <<'DOCKERFILE'"; cat infra/nas/postgres/Dockerfile; echo 'DOCKERFILE'
  echo 'docker build -t eventer-postgres:18-walg /opt/eventer-pg'
  echo 'install -d -m 755 /data/pg /data/pg/18 && install -d -o 999 -g 999 -m 700 /data/pg/18/docker'
  echo 'touch /opt/eventer-pg/READY'; } > $UD

IID=$(aws ec2 run-instances \
  --image-id resolve:ssm:/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-x86_64 \
  --instance-type t3.small --iam-instance-profile Name=$PROFILE \
  --security-group-ids $SG --associate-public-ip-address \
  --block-device-mappings 'DeviceName=/dev/xvda,Ebs={VolumeSize=20,VolumeType=gp3,Encrypted=true}' \
  --metadata-options HttpTokens=required,HttpPutResponseHopLimit=2 \
  --user-data file://$UD \
  --tag-specifications 'ResourceType=instance,Tags=[{Key=Name,Value=eventer-db-dr}]' \
  --query 'Instances[0].InstanceId' --output text)
aws ec2 wait instance-running --instance-ids $IID
DNS=$(aws ec2 describe-instances --instance-ids $IID --query 'Reservations[0].Instances[0].PublicDnsName' --output text)
echo "IID=$IID SG=$SG DNS=$DNS"                    # 장애 기록에 남김
```

| 선택 | 이유 |
| :--- | :--- |
| `t3.small` (x86) | Dockerfile의 WAL-G 바이너리가 amd64용. Graviton(t4g)은 쓰지 않습니다 |
| `HttpPutResponseHopLimit=2` | 컨테이너 안의 WAL-G가 인스턴스 역할 자격 증명(IMDSv2)에 닿으려면 홉이 하나 더 필요합니다. 1이면 `NoCredentialProviders` 오류 |
| DB 포트 | NAS와 같게 두어 DB URL에서 **호스트만** 바꾸면 되게 합니다 |

> ⚠️ 장애 기간에는 인스턴스를 **중지(stop)하지 않습니다**. 다시 켜면 공인 IP·DNS가 바뀌어 Lambda 재배포가 또 필요합니다(재부팅은 괜찮음).

### 4.3. EC2 접속 + WAL-G 설정 (EC2, root)
콘솔 Session Manager 또는 `aws ssm start-session --target $IID`로 접속합니다.
```bash
sudo -i
cloud-init status --wait && ls /opt/eventer-pg/READY      # 이미지 빌드 완료 확인 (수 분)
cd /opt/eventer-pg
WAL=<4.1의 WAL>; DR_ID=<4.1의 DR_ID>; DB_PORT=<4.1의 DB_PORT>
umask 077
cat > walg.env <<EOF
WALG_S3_PREFIX=s3://$WAL/eventer
AWS_REGION=ap-northeast-1
WALG_COMPRESSION_METHOD=zstd
WALG_LIBSODIUM_KEY_TRANSFORM=hex
PGHOST=/var/run/postgresql
PGUSER=postgres
EOF
read -rs -p 'WALG_LIBSODIUM_KEY: ' K; echo "WALG_LIBSODIUM_KEY=$K" >> walg.env; unset K; echo
docker run --rm --env-file walg.env --entrypoint wal-g eventer-postgres:18-walg backup-list
```
`backup-list`에 최근 일요일 베이스 백업이 보이면 정상입니다. 액세스 키는 넣지 않습니다(인스턴스 역할 사용).

### 4.4. 베이스 백업 복원 + WAL 재생 (EC2, root)
```bash
docker run --rm --env-file walg.env -u postgres -v /data/pg:/var/lib/postgresql \
  --entrypoint wal-g eventer-postgres:18-walg backup-fetch /var/lib/postgresql/18/docker LATEST
install -o 999 -g 999 -m 600 /dev/null /data/pg/18/docker/recovery.signal

docker run -d --name eventer-postgres --restart unless-stopped --env-file walg.env \
  -v /data/pg:/var/lib/postgresql -p $DB_PORT:5432 --shm-size=256m \
  eventer-postgres:18-walg postgres \
  -c archive_mode=on \
  -c "archive_command=WALG_S3_PREFIX=s3://$WAL/$DR_ID wal-g wal-push %p" \
  -c archive_timeout=300 \
  -c "restore_command=wal-g wal-fetch %f %p"

# f 가 나올 때까지 반복 (재생할 WAL 양에 따라 수 분~수십 분)
docker exec -u postgres eventer-postgres psql -XAtc 'SELECT pg_is_in_recovery()'
docker logs eventer-postgres 2>&1 | grep -E 'last completed transaction|redo done|selected new timeline'
```
- `recovery_target_time`을 주지 않았으므로 S3에 있는 **마지막 WAL까지** 재생한 뒤 자동으로 쓰기 가능 상태(promote, 새 타임라인)가 됩니다.
- `last completed transaction was at log time …` 값이 **데이터 기준 시각**입니다. 장애 기록에 남깁니다(이후 쓰기는 유실).
- `ssl=on`, 인증서, `hostssl` 규칙은 NAS 데이터 폴더에서 그대로 복원되었습니다.

### 4.5. 검증 + 장애 기간 백업 시작 (EC2, root)
```bash
DB=<운영 DB 이름>
docker exec -u postgres eventer-postgres psql -X -d $DB -c "
SELECT 'schema_migrations', version::text || CASE WHEN dirty THEN ' DIRTY' ELSE '' END FROM schema_migrations
UNION ALL SELECT 'users', count(*)::text FROM users
UNION ALL SELECT 'events', count(*)::text FROM events
UNION ALL SELECT 'artists', count(*)::text FROM artists
UNION ALL SELECT 'venues', count(*)::text FROM venues"

# EC2 타임라인의 첫 베이스 백업 → DR 경로. 이후 매일 03:00(UTC) 반복
docker exec -u postgres -e WALG_S3_PREFIX=s3://$WAL/$DR_ID eventer-postgres \
  wal-g backup-push /var/lib/postgresql/18/docker
echo "0 3 * * * docker exec -u postgres -e WALG_S3_PREFIX=s3://$WAL/$DR_ID eventer-postgres wal-g backup-push /var/lib/postgresql/18/docker" | crontab -
docker exec -u postgres eventer-postgres psql -XAtc 'SELECT archived_count, failed_count FROM pg_stat_archiver'
```
`schema_migrations`가 `DIRTY`가 아니고 행 수가 상식적이면 통과입니다. `failed_count`가 늘면 IAM·IMDS 홉 설정을 확인합니다.

개발 PC에서 외부 접속(SSL)도 확인합니다(`psql`이 있을 때):
```bash
psql "postgresql://<사용자>@$DNS:$DB_PORT/<DB>?sslmode=require" -c 'SELECT 1'
```

### 4.6. Lambda 전환 (개발 PC)
```bash
gh secret set PROD_DATABASE_URL          # 프롬프트에 붙여넣기 (셸 기록에 남지 않음)
#   postgresql://<사용자>:<비밀번호>@<DNS>:<DB 포트>/<DB>?sslmode=require&connect_timeout=5
gh workflow run deploy.yml --ref release -f stage=prod
gh run watch
```
- API·공유 미리보기 두 Lambda 모두 `DatabaseUrl` 파라미터 하나로 바뀝니다.
- ⚠️ 장애 기간에 **로컬 `make deploy`를 하지 않습니다**. `backend/.env`의 NAS 주소로 되돌아갑니다(꼭 해야 하면 `.env`의 `PROD_DATABASE_URL`도 EC2로 바꿉니다).

### 4.7. 서비스 확인
- `https://eventermap.com`에서 지도에 이벤트가 보이는지, 로그인·이벤트 상세가 되는지 확인합니다.
- 가벼운 쓰기 하나(예: 관심 이벤트 토글 후 되돌리기)를 해 보고, EC2에서 `pg_stat_archiver.archived_count`가 5분 안에 늘어나는지 봅니다.
- CloudWatch Logs에 DB 연결 오류(`connection refused`, `no encryption`)가 없는지 봅니다.

### 4.8. NAS가 다시 켜지면 (NAS, root)
Lambda는 EC2를 보고 있으므로 NAS에는 쓰기가 들어오지 않지만, 혼동과 낡은 백업을 막기 위해 **복귀 전까지 멈춰 둡니다**.
```bash
docker stop eventer-postgres
```
DSM 작업 스케줄러의 일일 덤프·주간 `backup-push` 작업도 **비활성화**합니다(복귀 후 다시 켬). 데이터 폴더는 지우지 않습니다.

---

## 5. 장애 기간 운영

| 항목 | 내용 |
| :--- | :--- |
| 백업 | WAL은 5분마다, 베이스 백업은 매일 `s3://<WAL>/<DR_ID>/`. 버킷 수명 주기로 35일 후 만료되므로 **30일 안에 복귀**합니다 |
| 덤프 백업 | 없음(EC2 역할에 덤프 버킷 쓰기 권한 없음). WAL-G 백업만 유지됩니다 |
| 스키마 마이그레이션 | 가능하면 하지 않습니다. 꼭 필요하면 개발 PC에서 EC2 URL로 `make migrateup` |
| 비용 | 하루 약 $0.85. 복귀 후 §6.5에서 반드시 정리 |
| 보안 | DB 포트가 인터넷에 열려 있습니다(NAS와 동일 수준: `hostssl` + `scram-sha-256`) |

---

## 6. 복귀 (EC2 ➔ NAS)

EC2의 WAL을 NAS에 물리 복원하는 방식입니다. **쓰기만 잠시 막고 조회는 계속 가능**하며, NAS의 옛 데이터가 있든 없든 같은 절차입니다.

### 6.1. NAS 상태 확인
DSM 접속, 디스크·RAID 정상, `/volume2` 여유 공간(데이터 크기의 3배 이상), 외부에서 DDNS 도달 가능 여부를 확인합니다.

### 6.2. EC2 쓰기 동결 + 마지막 WAL 업로드 (EC2, root)
```bash
P="docker exec -u postgres eventer-postgres psql -XAt"
$P -c "ALTER SYSTEM SET default_transaction_read_only = on" -c "SELECT pg_reload_conf()"
$P -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE backend_type='client backend' AND pid <> pg_backend_pid()"
# 이 세션만 읽기 전용 해제 → CHECKPOINT로 WAL 기록을 만들어 세그먼트 전환이 반드시 일어나게 함
LAST=$($P -q -c "SET default_transaction_read_only = off" -c "CHECKPOINT" \
  -c "SELECT pg_walfile_name(pg_switch_wal())"); echo "LAST=$LAST"
$P -c "SELECT last_archived_wal FROM pg_stat_archiver"   # LAST와 같아질 때까지 반복
```
이 시점부터 앱의 쓰기 요청은 실패하고 조회는 정상입니다. 시각을 기록합니다.

### 6.3. NAS에 복원 (NAS, root)
```bash
cd /volume2/docker/eventer-postgres
docker stop eventer-postgres 2>/dev/null || true
mv data data.pre-failback-$(date +%Y%m%d%H%M)           # 옛 데이터 보존 (있다면)
install -d -m 755 data data/18 && install -d -o 999 -g 999 -m 700 data/18/docker
DRP=s3://<WAL>/<DR_ID>
docker run --rm --env-file walg.env -e WALG_S3_PREFIX=$DRP -u postgres -v "$PWD/data:/var/lib/postgresql" \
  --entrypoint wal-g eventer-postgres:18-walg backup-fetch /var/lib/postgresql/18/docker LATEST
install -o 999 -g 999 -m 600 /dev/null data/18/docker/recovery.signal
```
`compose.yml`의 `command`에 **임시로** 추가합니다(§4.5의 NAS 시점 복구와 같은 방식, 경로만 DR):
```yaml
      - -c
      - restore_command=WALG_S3_PREFIX=s3://<WAL>/<DR_ID> wal-g wal-fetch %f %p
```
```bash
docker compose up -d
docker exec -u postgres eventer-postgres psql -XAtc 'SELECT pg_is_in_recovery()'   # f 까지 대기
```
NAS IAM 사용자는 WAL 버킷 전체 읽기 권한이 있어 DR 경로도 읽을 수 있습니다. `archive_command`는 원래대로 `eventer/`이므로, 새 타임라인(3)의 WAL은 운영 경로로 다시 쌓입니다.

### 6.4. 비교 후 Lambda 되돌리기
1. NAS와 EC2에서 §4.5의 행 수 쿼리를 각각 실행해 **값이 같은지** 확인합니다.
2. `compose.yml`에서 임시 `restore_command` 두 줄을 지우고 `docker compose up -d`로 재기동합니다.
3. 개발 PC:
   ```bash
   gh secret set PROD_DATABASE_URL     # 원래 NAS URL (원래 없던 Secret이면: gh secret delete PROD_DATABASE_URL)
   gh workflow run deploy.yml --ref release -f stage=prod && gh run watch
   ```
4. §4.7과 같은 방법으로 서비스와 쓰기를 확인합니다.

### 6.5. 마무리
```bash
# NAS (root): 새 타임라인 기준 백업을 즉시 만들고 DSM 스케줄 작업을 다시 활성화
docker exec -u postgres eventer-postgres wal-g backup-push /var/lib/postgresql/18/docker
/volume2/scripts/pg-backup.sh backup
docker exec -u postgres eventer-postgres psql -c "SELECT archived_count, failed_count FROM pg_stat_archiver;"
```
```bash
# 개발 PC: EC2 정리 (볼륨 스냅샷은 2주 보관 후 삭제)
VOL=$(aws ec2 describe-instances --instance-ids $IID \
  --query 'Reservations[0].Instances[0].BlockDeviceMappings[0].Ebs.VolumeId' --output text)
aws ec2 create-snapshot --volume-id $VOL --description "eventer-db-dr final $DR_ID"
aws ec2 terminate-instances --instance-ids $IID && aws ec2 wait instance-terminated --instance-ids $IID
aws ec2 delete-security-group --group-id $SG
```
- `s3://<WAL>/<DR_ID>/`는 35일 후 자동 만료됩니다. 따로 지우지 않습니다.
- NAS의 `data.pre-failback-*`는 2주 뒤 삭제합니다.
- 장애 기록에 정리: 발견·전환·복귀 시각, 데이터 기준 시각(4.4), 쓰기 동결 구간(6.2), 유실 추정 범위.

---

## 7. 문제 해결

| 증상 | 원인 / 조치 |
| :--- | :--- |
| `backup-list`가 `NoCredentialProviders` | IMDS 홉 제한이 1 → `aws ec2 modify-instance-metadata-options --instance-id $IID --http-put-response-hop-limit 2 --http-tokens required` |
| `backup-list`가 `AccessDenied` | 인스턴스 프로파일 누락 또는 스택 미배포(§2) |
| 복호화 오류 (`libsodium`, `decrypt`) | `WALG_LIBSODIUM_KEY` 오타 또는 `_TRANSFORM=hex` 누락 |
| `wal-push`가 `AccessDenied` | `archive_command` 경로가 `eventer-dr-`로 시작하지 않음. 역할은 그 경로에만 쓸 수 있음 |
| Lambda에서 `no encryption` / `no pg_hba.conf entry` | URL에 `sslmode=require` 누락 |
| Lambda에서 타임아웃 | 보안 그룹의 DB 포트 인바운드, 또는 URL 포트 확인 |
| 재생이 너무 오래 걸림 | 마지막 베이스 백업 이후 WAL이 많은 것. 기다립니다(`docker logs`로 진행 확인) |
| `wal-push`가 반복 실패해 디스크 증가 | `docker logs eventer-postgres` 확인. 20 GB가 차면 DB가 멈춥니다 |

---

## 8. 리허설 (분기 1회, 운영 영향 없음)

NAS가 정상일 때 §4.1~4.5만 수행하고 정리합니다. 운영 경로는 읽기만 하므로 안전합니다.
- `DR_ID=eventer-dr-drill-$(date -u +%Y%m%d)`로 경로를 구분합니다.
- 보안 그룹 인바운드는 `0.0.0.0/0` 대신 **내 IP/32**만 엽니다(운영 데이터 사본이 뜨므로).
- §4.6(Lambda 전환)은 하지 않습니다. 행 수가 운영 NAS와 거의 같으면 합격입니다.
- 걸린 시간을 기록해 RTO 추정치를 갱신합니다. 끝나면 §6.5의 EC2 정리만 수행합니다(스냅샷 생략 가능).

---
*문서 최종 업데이트: 2026-12-01*
