# 5-Minute Quickstart

```bash
go run ./cmd/agentpay serve
```

```bash
curl -s -X POST http://127.0.0.1:8080/v1/negotiations \
  -H 'Content-Type: application/json' \
  -d '{"scenarioId":"within-mandate","autoRun":true}' \
  | jq '{status, token: .payment.token, receipt: .receipt.receiptHash}'
```

```bash
go run ./cmd/agentpay demo --scenario within-mandate
go run ./cmd/agentpay demo --scenario needs-approval --approve --json
```

Web UI: `cd apps/web && npm install && npm run dev` → open `/demo`.
