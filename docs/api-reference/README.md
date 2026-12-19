# API Reference

Base URL (local): `http://127.0.0.1:8080`

| Method | Path | Status |
| --- | --- | --- |
| GET | `/v1/health` | 200 |
| GET | `/v1/scenarios` | 200 |
| GET | `/v1/merchants` | 200 |
| POST | `/v1/negotiations` | 201 |
| GET | `/v1/negotiations/{id}` | 200 |
| POST | `/v1/negotiations/{id}/step` | 200 |
| POST | `/v1/negotiations/{id}/run` | 200 |
| POST | `/v1/negotiations/{id}/approve` | 200 |
| POST | `/v1/negotiations/{id}/decline` | 200 |
| POST | `/v1/receipts/verify` | 200 |

CORS allows `localhost` / `127.0.0.1` origins for local development.
