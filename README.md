# PulseCheck — API Health Monitor

A lightweight, real-time API health monitoring dashboard built with **Go (Gin)** and **React (Vite + Tailwind CSS)**. Register public HTTP/HTTPS endpoints, run live health checks with SSRF protection, measure response latency in milliseconds, and monitor availability from a clean dark-themed dashboard.

## Technology Stack

**Backend**
- Go (standard `net/http`, `sync.RWMutex`, `context`)
- Gin Web Framework (`github.com/gin-gonic/gin`, `github.com/gin-contrib/cors`)
- Thread-safe in-memory storage

**Frontend**
- React 19 (JavaScript)
- Vite
- Tailwind CSS
- Lucide React icons
- Browser Fetch API (`http://localhost:8080`)

## Features

- **Real HTTP Health Checks**: Executes live HTTP `GET` requests with a 5-second timeout (`UP` for status `200–399`; `DOWN` for `400+`, timeouts, or connection errors).
- **Dashboard Metrics**: Tracks total monitored APIs, UP count, DOWN count, and average response time in milliseconds.
- **Endpoint Management**: Add endpoints with client and server validation, prevent duplicate URLs, manually refresh single endpoints, refresh all endpoints concurrently, and delete endpoints with confirmation.
- **SSRF Protection**: Rejects malformed URLs, non-HTTP/HTTPS schemes, `localhost`, internal hostnames, and private/reserved IP ranges at validation, dial, and redirect stages.
- **Responsive Dark UI**: Sidebar navigation (`Overview`, `All Endpoints`, `Settings` preview), toast notifications, loading indicators, empty states, and mobile drawer support.

## Folder Structure

```text
pulsecheck/
├── backend/
│   ├── handlers/
│   │   └── endpoint_handler.go
│   ├── models/
│   │   └── endpoint.go
│   ├── services/
│   │   └── health_checker.go
│   ├── storage/
│   │   └── memory.go
│   ├── go.mod
│   └── main.go
├── frontend/
│   ├── src/
│   │   ├── components/
│   │   │   ├── AddEndpointModal.jsx
│   │   │   ├── EndpointCard.jsx
│   │   │   ├── Sidebar.jsx
│   │   │   └── StatsCards.jsx
│   │   ├── services/
│   │   │   └── api.js
│   │   ├── App.jsx
│   │   ├── index.css
│   │   └── main.jsx
│   ├── index.html
│   ├── package.json
│   └── vite.config.js
├── .gitignore
└── README.md
```

## Installation & Startup

### Prerequisites
- **Go** 1.21+
- **Node.js** 18+ and **npm**

### 1. Start the Backend (Port 8080)

```bash
cd backend
go mod tidy
go run .
```

The backend API will be available at `http://localhost:8080`.

### 2. Start the Frontend (Port 5173)

In a separate terminal:

```bash
cd frontend
npm install
npm run dev
```

Open the local application at `http://localhost:5173`.

## API Route Documentation

| Method | Route | Description |
| :--- | :--- | :--- |
| `GET` | `/api/health` | Returns backend service health status. |
| `GET` | `/api/endpoints` | Lists all registered endpoints and their latest check data. |
| `POST` | `/api/endpoints` | Registers a new endpoint (`{ "name": "...", "url": "..." }`), validates against SSRF/duplicates, and runs an initial check. |
| `POST` | `/api/endpoints/:id/check` | Runs a fresh HTTP health check for the specified endpoint ID. |
| `POST` | `/api/endpoints/check-all` | Concurrently checks all registered endpoints and returns the updated list. |
| `DELETE` | `/api/endpoints/:id` | Removes an endpoint from memory. |
