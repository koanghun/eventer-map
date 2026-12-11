# 📚 Eventer Map Wiki

Eventer Map 프로젝트의 통합 위키입니다. API-First 풀스택 아키텍처(OpenAPI 3.0 + Go `net/http` + `sqlc` + React/TypeScript `Orval`)에 관한 모든 설계 및 개발 가이드가 이곳에 정리되어 있습니다.

## 🧭 목차 (Navigation)

### 🏗️ 아키텍처 및 기술 스택
- [기술 스택 명세서 (Tech Stack)](./TECH_STACK.md)
- [시스템 아키텍처 (System Architecture - 백엔드 4계층 & 프론트엔드 통합 검색/신규 이벤트 알림/개인화 필터/이벤트 공유/지도 연동)](./ARCHITECTURE.md)
- [데이터 신뢰도 시스템: 거버넌스 정책 · 신용 점수 · 수정 요청 (Data Governance & Credit Policy)](./DATA_GOVERNANCE_AND_CREDIT_POLICY.md)
- [AWS 서버리스 & 정적 배포 가이드 (AWS Deployment Guide - S3/CloudFront/Lambda/NAS DB, DB 백업·복구·SSL, 공유 미리보기 Lambda, GitHub Actions CI/CD)](./AWS_DEPLOYMENT_GUIDE.md)
- [NAS 장애 시 EC2 임시 DB 전환 절차서 (DR Runbook - WAL-G 콜드 스탠바이 전환·복귀·리허설)](./DB_DR_EC2_RUNBOOK.md)

### 🔌 API 및 인증
- [API 상세 설계서 (API Specification)](./API_SPECIFICATION.md)
- [인증 아키텍처 & OAuth 플로우 (Google · X Auth Flow)](./AUTH_FLOW.md)
- [이메일 인증 서비스 및 SMTP 설정 가이드 (Email Verification Guide)](./EMAIL_VERIFICATION_GUIDE.md)
- [프론트엔드 Orval 라이브러리 가이드 (Orval Guide)](./ORVAL_GUIDE.md)

### 🗄️ 데이터베이스
- [DB 테이블 스키마 명세 및 인덱스 최적화 (Database Schema)](./DATABASE_SCHEMA.md)
- [DB 마이그레이션 가이드 및 버전 이력 (Database Migration Guide)](./DATABASE_MIGRATION_GUIDE.md)
- [sqlc 가이드 및 사용 설명서 (SQLC Guide)](./SQLC_GUIDE.md)

### 🐹 백엔드 가이드
- [Go 표준 라이브러리 가이드 (Go Standard Library Guide)](./GO_STD_LIB_GUIDE.md)

### 🤖 AI 마스코트 봇
- [イベマちゃん 운영 가이드 (AI Bot Guide - 봇 계정·로컬 LLM 설정, 실행 옵션, 게시·답장·기억·이벤트 제안, 서버 제한, 문제 해결)](./AI_BOT_GUIDE.md)
