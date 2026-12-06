.PHONY: install-tools generate vet test ci build build-EventerMapApiFunction build-SharePreviewFunction deploy deploy-guided setup-oidc setup-db-backup local db-snapshot migrateup migratedown migrateversion

-include .env
export

STACK_NAME ?= eventer-map-stack
AWS_REGION ?= ap-northeast-1
ARTIFACT_BUCKET ?=
OIDC_STACK_NAME ?= eventer-map-github-oidc
DB_BACKUP_STACK_NAME ?= eventer-map-db-backup
GITHUB_ORG ?= koanghun
GITHUB_REPO ?= eventer-map
GITHUB_BRANCH ?= *
EXISTING_OIDC_PROVIDER_ARN ?=
OAPI_CODEGEN_VERSION ?= v2.8.2
SQLC_VERSION ?= v1.31.1

export PATH := $(HOME)/go/bin:$(HOME)/.local/bin:/usr/local/bin:/snap/bin:$(PATH):/home/parkkh/go/bin

install-tools:
	@if ! command -v oapi-codegen >/dev/null 2>&1; then \
		echo "Installing oapi-codegen ($(OAPI_CODEGEN_VERSION))..."; \
		GOTOOLCHAIN=auto go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@$(OAPI_CODEGEN_VERSION); \
	fi
	@if ! command -v sqlc >/dev/null 2>&1; then \
		echo "Installing sqlc ($(SQLC_VERSION))..."; \
		GOTOOLCHAIN=auto go install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION); \
	fi

generate: install-tools
	@echo "Generating OpenAPI code..."
	oapi-codegen -generate types,std-http,spec -package handler api/openapi.yaml > internal/handler/openapi.gen.go
	@echo "Generating SQL code..."
	sqlc generate
	@echo "Done."

vet:
	go vet ./...

test:
	go test -v -race ./...

ci: vet test build

# Target invoked by AWS SAM (if using 'sam build')
build-EventerMapApiFunction:
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -tags lambda.norpc -ldflags="-s -w" -o $(ARTIFACTS_DIR)/bootstrap ./cmd/server

build-SharePreviewFunction: build-EventerMapApiFunction

# Direct Go cross-compilation for AWS Lambda (arm64) — works without SAM CLI!
build:
	@echo "Building Go Lambda binary (linux/arm64)..."
	@mkdir -p .build
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -tags lambda.norpc -ldflags="-s -w" -o .build/bootstrap ./cmd/server
	@echo "Build complete: .build/bootstrap"

# Guided interactive SAM deployment (creates samconfig.toml when SAM CLI is installed)
deploy-guided: build
	@if command -v sam >/dev/null 2>&1; then \
		sam deploy --guided --template-file template.yaml --stack-name $(STACK_NAME) --region $(AWS_REGION) --capabilities CAPABILITY_IAM; \
	else \
		echo "Error: AWS SAM CLI is not installed. Use 'make deploy' (which uses AWS CLI CloudFormation directly)."; \
		exit 1; \
	fi

# Provision GitHub Actions OIDC Provider + IAM Deploy Role
setup-oidc:
	@echo "Deploying GitHub Actions OIDC stack ($(OIDC_STACK_NAME)) in $(AWS_REGION)..."
	@set -e; \
	EXISTING_ARN="$(EXISTING_OIDC_PROVIDER_ARN)"; \
	STACK_OWNS_PROVIDER=false; \
	if OWNED_OUT=$$(aws cloudformation describe-stack-resource --stack-name $(OIDC_STACK_NAME) --region $(AWS_REGION) \
		--logical-resource-id GitHubOIDCProvider 2>&1); then \
		STACK_OWNS_PROVIDER=true; \
	elif ! printf '%s' "$$OWNED_OUT" | grep -q "does not exist"; then \
		echo "ERROR: could not check whether $(OIDC_STACK_NAME) owns the GitHub OIDC Provider:" >&2; \
		echo "$$OWNED_OUT" >&2; \
		exit 1; \
	fi; \
	if [ "$$STACK_OWNS_PROVIDER" = true ]; then \
		if [ -n "$$EXISTING_ARN" ]; then \
			echo "ERROR: $(OIDC_STACK_NAME) owns the GitHub OIDC Provider; passing EXISTING_OIDC_PROVIDER_ARN would delete it." >&2; \
			exit 1; \
		fi; \
		echo "Stack already owns the GitHub OIDC Provider; keeping it stack-managed."; \
	elif [ -z "$$EXISTING_ARN" ]; then \
		EXISTING_ARN=$$(aws iam list-open-id-connect-providers --query "OpenIDConnectProviderList[?ends_with(Arn, ':oidc-provider/token.actions.githubusercontent.com')].Arn | [0]" --output text 2>/dev/null || true); \
		if [ "$$EXISTING_ARN" = "None" ]; then EXISTING_ARN=""; fi; \
	fi; \
	if [ -n "$$EXISTING_ARN" ]; then \
		echo "Reusing existing GitHub OIDC Provider: $$EXISTING_ARN"; \
	fi; \
	aws cloudformation deploy \
		--template-file github-oidc.yaml \
		--stack-name $(OIDC_STACK_NAME) \
		--region $(AWS_REGION) \
		--capabilities CAPABILITY_NAMED_IAM \
		--no-fail-on-empty-changeset \
		--parameter-overrides \
			GitHubOrg="$(GITHUB_ORG)" \
			GitHubRepo="$(GITHUB_REPO)" \
			GitHubBranch="$(GITHUB_BRANCH)" \
			ExistingOIDCProviderArn="$$EXISTING_ARN"; \
	echo ""; \
	echo "GitHub Actions OIDC Outputs:"; \
	aws cloudformation describe-stacks --stack-name $(OIDC_STACK_NAME) --region $(AWS_REGION) \
		--query "Stacks[0].Outputs[*].[OutputKey,OutputValue]" --output table

# Provision the off-site DB backup bucket (Object Lock) + PutObject-only NAS IAM user (separate stack)
setup-db-backup:
	@echo "Deploying DB backup stack ($(DB_BACKUP_STACK_NAME)) in $(AWS_REGION)..."
	aws cloudformation deploy \
		--template-file db-backup.yaml \
		--stack-name $(DB_BACKUP_STACK_NAME) \
		--region $(AWS_REGION) \
		--capabilities CAPABILITY_NAMED_IAM \
		--no-fail-on-empty-changeset
	@aws cloudformation describe-stacks --stack-name $(DB_BACKUP_STACK_NAME) --region $(AWS_REGION) \
		--query "Stacks[0].Outputs[*].[OutputKey,OutputValue]" --output table

# Deploy using SAM CLI if installed, otherwise fallback to standard AWS CLI (cloudformation package + deploy)
deploy: build
	@set -e; \
	DEPLOY_DB_URL="$${PROD_DATABASE_URL:-$${DATABASE_URL}}"; \
	if [ -z "$$DEPLOY_DB_URL" ]; then \
		echo "Error: PROD_DATABASE_URL (or DATABASE_URL) is not set. Configure backend/.env or environment variables."; \
		exit 1; \
	fi; \
	if echo "$$DEPLOY_DB_URL" | grep -qE '(@|//)(localhost|127\.0\.0\.1|192\.168\.[0-9.]+|10\.[0-9.]+|172\.(1[6-9]|2[0-9]|3[0-1])\.[0-9.]+)(:|/)'; then \
		echo "Error: PROD_DATABASE_URL/DATABASE_URL points to a local or private IP address reachable only inside your LAN."; \
		echo "       Set PROD_DATABASE_URL in backend/.env to a publicly reachable DB host (e.g., DDNS/Neon/RDS) for AWS Lambda."; \
		exit 1; \
	fi; \
	if [ -z "$${JWT_SECRET}" ]; then \
		echo "Error: JWT_SECRET is not set. Set a strong secret in backend/.env or environment variables."; \
		exit 1; \
	fi; \
	if [ $${#ORIGIN_VERIFY_SECRET} -lt 32 ]; then \
		echo "Error: ORIGIN_VERIFY_SECRET must be at least 32 characters (openssl rand -hex 32). Set it in backend/.env or environment variables."; \
		exit 1; \
	fi; \
	set -- \
		"Stage=$${STAGE:-prod}" \
		"DatabaseUrl=$$DEPLOY_DB_URL" \
		"JwtSecret=$${JWT_SECRET}" \
		"OriginVerifySecret=$${ORIGIN_VERIFY_SECRET}" \
		"CookieSameSite=$${COOKIE_SAMESITE:-Lax}" \
		"XRequestEmail=$${X_REQUEST_EMAIL:-false}" \
		"SmtpPort=$${SMTP_PORT:-587}"; \
	AUTO_ORIGINS=""; \
	if [ -n "$${CUSTOM_DOMAIN_NAME}" ] && [ -n "$${ACM_CERTIFICATE_ARN}" ]; then AUTO_ORIGINS="https://$${CUSTOM_DOMAIN_NAME}"; fi; \
	CF_DOMAIN=$$(aws cloudformation describe-stacks --stack-name $(STACK_NAME) --region $(AWS_REGION) \
		--query "Stacks[0].Outputs[?OutputKey=='CloudFrontDomainName'].OutputValue | [0]" --output text 2>/dev/null || true); \
	case "$$CF_DOMAIN" in ""|None) ;; *) AUTO_ORIGINS="$$AUTO_ORIGINS https://$$CF_DOMAIN"; set -- "$$@" "CloudFrontDomain=$$CF_DOMAIN" ;; esac; \
	CORS_EXTRA=$$(printf '%s' "$${CORS_ORIGINS}" | tr ',' '\n' | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$$//' -e 's:/*$$::' \
		| awk -v auto="$$AUTO_ORIGINS" 'BEGIN { n = split(auto, a, " "); for (i = 1; i <= n; i++) skip[a[i]] = 1 } NF && !skip[$$0] && !seen[$$0]++' \
		| paste -sd, -); \
	if [ -n "$${COOKIE_DOMAIN}" ]; then set -- "$$@" "CookieDomain=$${COOKIE_DOMAIN}"; fi; \
	if [ -n "$${GOOGLE_CLIENT_ID}" ]; then set -- "$$@" "GoogleClientId=$${GOOGLE_CLIENT_ID}"; fi; \
	if [ -n "$${X_CLIENT_ID}" ]; then set -- "$$@" "XClientId=$${X_CLIENT_ID}"; fi; \
	if [ -n "$${X_CLIENT_SECRET}" ]; then set -- "$$@" "XClientSecret=$${X_CLIENT_SECRET}"; fi; \
	if [ -n "$${X_REDIRECT_URI}" ]; then set -- "$$@" "XRedirectUri=$${X_REDIRECT_URI}"; fi; \
	if [ -n "$${CUSTOM_DOMAIN_NAME}" ]; then set -- "$$@" "CustomDomainName=$${CUSTOM_DOMAIN_NAME}"; fi; \
	if [ -n "$${ACM_CERTIFICATE_ARN}" ]; then set -- "$$@" "AcmCertificateArn=$${ACM_CERTIFICATE_ARN}"; fi; \
	if [ -n "$${SMTP_HOST}" ]; then set -- "$$@" "SmtpHost=$${SMTP_HOST}"; fi; \
	if [ -n "$${SMTP_USER}" ]; then set -- "$$@" "SmtpUser=$${SMTP_USER}"; fi; \
	if [ -n "$${SMTP_PASSWORD}" ]; then set -- "$$@" "SmtpPassword=$${SMTP_PASSWORD}"; fi; \
	if [ -n "$${SMTP_FROM}" ]; then set -- "$$@" "SmtpFrom=$${SMTP_FROM}"; fi; \
	if command -v sam >/dev/null 2>&1; then \
		echo "Deploying with AWS SAM CLI..."; \
		set -- "$$@" "CorsOrigins=\"$$CORS_EXTRA\""; \
		sam deploy --template-file template.yaml --stack-name $(STACK_NAME) --region $(AWS_REGION) \
			--resolve-s3 --capabilities CAPABILITY_IAM --no-confirm-changeset --no-fail-on-empty-changeset \
			--parameter-overrides "$$@"; \
	else \
		echo "Deploying with AWS CLI (CloudFormation) in $(AWS_REGION)..."; \
		set -- "$$@" "CorsOrigins=$$CORS_EXTRA"; \
		if [ -z "$(ARTIFACT_BUCKET)" ]; then \
			ACCOUNT_ID=$$(aws sts get-caller-identity --query Account --output text); \
			BUCKET="$(STACK_NAME)-artifacts-$${ACCOUNT_ID}-$(AWS_REGION)"; \
			if ! aws s3api head-bucket --bucket "$$BUCKET" --region $(AWS_REGION) 2>/dev/null; then \
				echo "Creating deployment artifact bucket: s3://$$BUCKET"; \
				aws s3 mb "s3://$$BUCKET" --region $(AWS_REGION); \
			fi; \
		else \
			BUCKET="$(ARTIFACT_BUCKET)"; \
			echo "Using existing artifact bucket: s3://$$BUCKET"; \
		fi; \
		aws cloudformation package \
			--template-file template.yaml \
			--s3-bucket "$$BUCKET" \
			--output-template-file .build/packaged.yaml \
			--region $(AWS_REGION); \
		aws cloudformation deploy \
			--template-file .build/packaged.yaml \
			--stack-name $(STACK_NAME) \
			--region $(AWS_REGION) \
			--capabilities CAPABILITY_IAM CAPABILITY_AUTO_EXPAND \
			--no-fail-on-empty-changeset \
			--parameter-overrides "$$@"; \
	fi

local:
	sam local start-api

# Encrypted pre-migration snapshot to S3 (scripts/pg-backup.env). Emergency bypass: SKIP_DB_SNAPSHOT=1
db-snapshot:
	@if [ "$(SKIP_DB_SNAPSHOT)" = "1" ]; then \
		echo "WARNING: SKIP_DB_SNAPSHOT=1 - migrating without a pre-migration snapshot"; \
	else \
		../scripts/pg-backup.sh backup --kind pre-migrate; \
	fi

migrateup: db-snapshot
	go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest -path db/migration -database "$(DATABASE_URL)" up

migratedown: db-snapshot
	go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest -path db/migration -database "$(DATABASE_URL)" down

migrateversion:
	go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest -path db/migration -database "$(DATABASE_URL)" version
