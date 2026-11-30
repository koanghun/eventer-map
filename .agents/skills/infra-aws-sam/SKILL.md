---
name: infra-aws-sam
description: >-
  Use this skill when modifying AWS SAM / CloudFormation templates (backend/template.yaml,
  backend/github-oidc.yaml), IAM policies, Lambda/S3/CloudFront/DynamoDB configuration,
  environment variable definitions, or frontend/nginx.conf in Eventer Map.
---

# Infrastructure & AWS SAM IaC (`infra-aws-sam`)

Eventer Map manages all AWS infrastructure in `backend/template.yaml` (stack `eventer-map-stack`, default region `ap-northeast-1`) and CI/CD OIDC IAM in `backend/github-oidc.yaml`.

---

## 1. AWS Architecture & Resource Invariants

1. **Lambda (`EventerMapApiFunction`)**:
   - Read runtime, architecture, timeout, and memory from `backend/template.yaml` (`Globals.Function`) instead of copies here. Keep `Metadata.BuildMethod: makefile` and a Linux/arm64-compatible build.
   - API Gateway is an HTTP API (payload 2.0) with a `$default` route; throttling lives in `Globals.HttpApi.DefaultRouteSettings`. CORS is handled by the Go middleware, not the gateway.
   - `CORS_ORIGINS` & `X_REDIRECT_URI`: Automatically include `https://${FrontendDistribution.DomainName}` via `!If` / `!Sub`.
2. **MediaBucket (`AWS::S3::Bucket` + `MediaBucketPolicy`)**:
   - AES256 encryption; public `s3:GetObject` allowed **ONLY** on `${MediaBucket.Arn}/artists/profiles/*`.
3. **OAuthStatesTable (`AWS::DynamoDB::Table`)**:
   - `BillingMode: PAY_PER_REQUEST`, hash key `state_hash` (`S`), TTL on `expires_at`, SSE enabled.
   - Lambda IAM policy grants ONLY `dynamodb:PutItem` and `dynamodb:DeleteItem`.
4. **FrontendBucket + CloudFront OAC**:
   - `FrontendBucket` blocks all public access (`PublicAccessBlockConfiguration` all `true`); `FrontendBucketPolicy` grants `s3:GetObject` ONLY to `cloudfront.amazonaws.com` conditioned on `AWS:SourceArn`.
   - `FrontendDistribution`: `redirect-to-https`, `http2and3`, `PriceClass_200`, `CustomErrorResponses` mapping `403` and `404` -> `200 /index.html` for React Router SPA routes.
5. **GitHub OIDC (`backend/github-oidc.yaml`)**:
   - Reuses existing `token.actions.githubusercontent.com` provider when `ExistingOIDCProviderArn` is supplied; scopes IAM role permissions to `${StackNamePrefix}-*` resources.

---

## 2. 6-File Backend Environment Variable Lockstep

Whenever adding, renaming, or removing a backend runtime/deployment variable, update **ALL 6** locations in lockstep:
1. `backend/template.yaml` (`Parameters` + `EventerMapApiFunction.Properties.Environment.Variables`)
2. `backend/.env.example` (documented default/placeholder)
3. `backend/Makefile` (`deploy` target `--parameter-overrides` for both `sam deploy` and `aws cloudformation deploy` fallback)
4. `.github/workflows/deploy.yml` (`deploy-backend` job `env:` mapping `secrets.*`/`vars.*`)
5. `scripts/check_aws_env.sh` (pre-flight check)
6. `scripts/setup_github_secrets.sh` (`REQUIRED_KEYS` or `OPTIONAL_KEYS` + `get_secret_value`)

*(Also update `wiki/AWS_DEPLOYMENT_GUIDE.md` table when documenting user-facing secrets/vars.)*

---

## 3. Validation & Role Checklists

```bash
# 1. Verify Linux/arm64 Lambda binary build
cd backend && make build && test -f .build/bootstrap

# 2. Verify template YAML syntax (and SAM/CFN validate if available)
python3 -c 'import yaml; yaml.safe_load(open("backend/template.yaml")); yaml.safe_load(open("backend/github-oidc.yaml")); print("YAML OK")' 2>/dev/null || true

# 3. Verify pre-flight & secrets checklist (read-only)
bash scripts/setup_github_secrets.sh --check || true
```

- **Coder**: Audit IAM least privilege and CloudFront SPA/CORS/cookie (`SameSite=None`, `Secure`) impacts; never hardcode secrets or widen S3/IAM wildcards unnecessarily; apply the 6-file env lockstep; verify Lambda `make build` and shell script syntax (`bash -n`).
- **Reviewer**: Check for leaked credentials, overly broad IAM/S3 policies, missing `NoEcho: true` on sensitive CloudFormation params, broken `sam` vs `aws cloudformation` fallback parity in `backend/Makefile`, or incomplete 6-file env lockstep.
