# Engineering Guidelines

## Project Goal

Build a reliable, maintainable meeting room booking backend for a technical assessment.

Read docs/REQUIREMENTS.md before planning or implementing changes.

## Architecture

- Use pragmatic Clean Architecture principles.
- Separate domain, application logic, HTTP transport, and persistence.
- Prefer a modular monolith.
- Avoid unnecessary abstractions and infrastructure.
- Use dependency injection where appropriate.
- Keep business logic independent of HTTP handlers.

## Technology

- Go
- Chi
- PostgreSQL
- pgx
- Goose migrations
- JWT authentication
- bcrypt password hashing
- Docker Compose
- OpenAPI

Prefer the Go standard library where practical.

## Engineering Rules

- Never compromise booking consistency.
- Enforce booking overlap prevention at the database level.
- Use transactions for operations involving multiple writes.
- Handle concurrency and race conditions explicitly.
- Validate all external inputs.
- Enforce role-based and resource-level authorization.
- Never hardcode secrets.
- Use structured logging without exposing sensitive information.
- Handle errors explicitly.
- Document assumptions and trade-offs.
- Do not introduce features outside the current milestone.

## Testing

- Write meaningful unit and integration tests.
- Use real PostgreSQL for database concurrency tests.
- Cover edge cases, authorization failures, and invalid inputs.
- Do not claim tests pass unless they have actually been executed.
- Run gofmt, go vet, go test, and race detection where applicable.

## Workflow

- Work on one milestone at a time.
- Do not automatically proceed to the next milestone.
- Do not commit or push without explicit authorization.
- Before implementation, explain the proposed approach.
- After implementation, list changed files, decisions, test results, and remaining limitations.
- Keep the code understandable enough for the developer to explain during an interview.

## Documentation

Maintain accurate README, API documentation, architecture notes, and AI usage disclosure.

Never generate fake test results, benchmarks, or development history.