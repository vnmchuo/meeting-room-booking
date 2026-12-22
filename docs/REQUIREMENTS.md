# Meeting Room Booking Service

## Functional Requirements

- Admins can manage meeting rooms.
- Authenticated users can search for available rooms.
- Users can create, update, and cancel their own bookings.
- Rooms must never be double-booked, including under concurrent requests.
- Support recurring bookings.
- Provide booking event notifications and reminders.
- Automatically release reserved rooms that are not used.
- Provide booking history.
- Admins can manage all bookings.
- Implement proper input validation, error handling, and consistent API responses.

## Technical Requirements

- Go backend with RESTful API.
- PostgreSQL as the primary database.
- Version-controlled database migrations and seed data.
- Authentication and role-based authorization.
- Containerized application that starts using Docker Compose.
- Environment configuration through .env.example.

## Deliverables

- Source code with meaningful Git commit history.
- README with local and Docker setup instructions.
- API documentation.
- Testing instructions.
- Documentation of libraries used.
- Architecture and database design notes.
- Key decisions, assumptions, trade-offs, and future improvements.
- Explanation of additional product or reliability improvements.
- Transparent documentation of AI coding tool usage.

## Optional

- CI/CD pipeline and deployment.
- Frontend application.

## AI Usage

AI-assisted development is permitted by the technical assessment. The developer must understand, explain, and be able to modify the resulting implementation.