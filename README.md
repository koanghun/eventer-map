# 🗺️ Eventer Map

出演者・会場をもとにイベントを地図上で探し、みんなで記録・共有できるコミュニティ型イベントマップサービスです。

![Eventer Map 地図画面](docs/images/map-screenshot.png)

> 日付範囲と出演者・会場検索でイベントを絞り込み、地図上のアバターマーカーで場所をひと目で確認できます。（画面：日本語 UI・ダークテーマ）

---

## ✨ 主な機能

| 機能 | 説明 |
| --- | --- |
| **地図で探す** | Google Maps 上に出演者のアバターマーカーを表示し、同じ座標のイベントはグループ情報ウィンドウにまとめて表示します。フィルター結果に合わせて自動で `fitBounds` / `panTo` します。 |
| **日付選択** | 範囲のドラッグ選択、クイックプリセット（`今日` / `1週間後` / `1ヶ月後`）、開始日のみの指定（`YYYY-MM-DD 以降`）に対応しています。 |
| **統合検索** | 出演者名・会場名を 1 つの入力欄からオートコンプリート（デバウンス + IME ガード）で検索できます。 |
| **パーソナライズフィルター** | フォロー中の出演者、ブックマーク・参加したイベントだけを地図に表示します。 |
| **新着イベント通知** | フォローしている出演者の新しいイベントを、ヘッダーの通知ベルと未読バッジでお知らせします。 |
| **コミュニティによるデータ検証** | ユーザーが登録したイベント・出演者・会場は `PENDING` 状態から始まり、信用スコア投票で承認または削除されます。承認済みデータは修正リクエストで改善します。 |
| **イベントスレッド** | イベントごとのスレッド投稿、おすすめ順の並び替え（BEST バッジ）、カーソル方式の無限スクロールを提供します。 |
| **共有** | `/e/{eventId}` リンクのコピー、X Web Intent での共有（出演者ハッシュタグを自動生成）、共有プレビュー（OG）に対応しています。 |
| **多言語・テーマ** | 한국어・日本語・English・中文、ライト／ダークテーマの切り替え。 |
| **ログイン** | メール（6 桁コード認証）、Google、X（Twitter）OAuth 2.0 + PKCE。 |

---

## 🏗️ 技術スタック

- **Frontend** — React 18・TypeScript・React Router v7・TanStack Query v5・Zustand・Tailwind CSS・Radix UI・`@react-google-maps/api`・i18next
- **Backend** — Go 標準ライブラリ `net/http`・AWS Lambda（`arm64`）・API Gateway・DynamoDB（OAuth state）・S3
- **Database** — PostgreSQL・`sqlc`・`golang-migrate`
- **API 契約** — OpenAPI 3.0（`backend/api/openapi.yaml`）→ `oapi-codegen`（Go）／`Orval`（TypeScript）でコード生成
- **Infra / CI・CD** — AWS SAM・S3 + CloudFront（OAC）・GitHub Actions + IAM OIDC

API ファースト構成で、OpenAPI 仕様と SQL クエリが唯一の信頼できる情報源（Single Source of Truth）です。バックエンドのハンドラー・リポジトリとフロントエンドの API フックはすべて生成コードのため、直接編集しません。

```
backend/api/openapi.yaml ──┬─ oapi-codegen ─▶ backend/internal/handler/openapi.gen.go
                           └─ Orval ────────▶ frontend/src/api/generated/**
backend/db/{migration,query}/*.sql ─ sqlc ──▶ backend/internal/repository/*.go
```

---

## 📁 ディレクトリ構成

```
eventer-map/
├── backend/            # Go API サーバー（ローカル HTTP サーバー / AWS Lambda 兼用）
│   ├── api/            # openapi.yaml
│   ├── cmd/server/     # エントリーポイント & 依存性注入
│   ├── db/             # migration/, query/
│   ├── internal/       # handler・service・repository・middleware・auth・storage・mailer
│   └── template.yaml   # AWS SAM テンプレート
├── frontend/           # React + TypeScript SPA
├── scripts/            # デプロイ・DB バックアップ／リストア・環境チェック用スクリプト
├── wiki/               # 設計・開発ガイド
└── Makefile            # コード生成・CI・デプロイ用コマンド
```

---

## 🚀 ローカル開発

### 事前準備

- Go、Node.js / npm、PostgreSQL
- Google Maps API キー（Maps JavaScript API、Geocoding API）

### 1. 環境変数

```bash
cp backend/.env.example backend/.env
cp frontend/.env.example frontend/.env
```

各 `.env.example` のコメントを参考に、`DATABASE_URL`、`JWT_SECRET`、`REACT_APP_GOOGLE_MAPS_API_KEY` などを設定します。ローカルでは `ENV=local`、`REACT_APP_API_URL=http://localhost:8080` を使用します。
SMTP・X OAuth の設定は任意です（SMTP 未設定時、認証コードはコンソールに出力されます）。

### 2. DB マイグレーション

```bash
cd backend && make migrateup DATABASE_URL="postgres://..."
```

### 3. サーバー起動

```bash
# Backend（デフォルト :8080）
cd backend && set -a && . ./.env && set +a && go run ./cmd/server

# Frontend（デフォルト :3000）
cd frontend && npm install && npm start
```

### 4. コード生成

`openapi.yaml` または `db/` 配下の SQL を変更した場合：

```bash
make generate        # oapi-codegen + sqlc + Orval
make verify-codegen  # 生成コードが最新か確認
```

---

## ✅ テスト & 検証

```bash
make test-be   # go vet、go test -race、Lambda arm64 ビルド
make test-fe   # tsc、ESLint、Jest、本番ビルド
make ci        # verify-codegen + test-be + test-fe
```

---

## ☁️ デプロイ（AWS）

デフォルトリージョンは `ap-northeast-1`（東京）で、`main` / `release` ブランチへの Push 時に GitHub Actions が検証後に自動デプロイします。手動デプロイの手順は以下のとおりです。

```bash
make deploy-check   # AWS 認証情報と .env のチェック
make deploy-init    # 初回のみ：SAM の対話式セットアップ
make deploy-all     # Backend（SAM）+ Frontend（S3/CloudFront）
make stack-outputs  # デプロイ済みの URL・リソース ID を確認
```

詳しい手順は [AWS デプロイガイド](wiki/AWS_DEPLOYMENT_GUIDE.md)（韓国語）を参照してください。

---

## 📚 ドキュメント

設計ドキュメントの一覧は [wiki/Home.md](wiki/Home.md) にあります（韓国語）。

- [技術スタック](wiki/TECH_STACK.md)・[システムアーキテクチャ](wiki/ARCHITECTURE.md)
- [API 仕様](wiki/API_SPECIFICATION.md)・[認証フロー](wiki/AUTH_FLOW.md)
- [DB スキーマ](wiki/DATABASE_SCHEMA.md)・[マイグレーションガイド](wiki/DATABASE_MIGRATION_GUIDE.md)
- [データガバナンス & 信用スコアポリシー](wiki/DATA_GOVERNANCE_AND_CREDIT_POLICY.md)

---

## 📮 Contact

- Email: eventermap.official@gmail.com
- X: [@eventermap](https://x.com/eventermap)
