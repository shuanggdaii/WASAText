# WASAText

A WhatsApp-style instant messaging web application built for the **Web and Software Architecture (WASA)** course at Sapienza University of Rome.

- **Backend**: Go (REST API + SQLite)
- **Frontend**: Vue 3 + Vite
- **Auth**: Simplified Bearer token (username-only login, no passwords)

---

## Quick Start

### Prerequisites

| Tool | Version | Notes |
|------|---------|-------|
| Go | ≥ 1.25 | `go version` to check |
| Node.js | ≥ 18 | `node -v` to check |
| Yarn | any | `npm install -g yarn` if missing |

> **No C compiler required.** The project uses `modernc.org/sqlite`, a pure-Go SQLite driver.

---

### 1. Download dependencies

```bash
# Set Go toolchain (use 'set' on Windows CMD)
export GOTOOLCHAIN=local

go mod tidy
go mod vendor
```

### 2. Start the backend

```bash
go run ./cmd/webapi
```

The server starts on **http://localhost:3000** by default. Logs are printed to stdout.

To use a custom port or database file:

```bash
go run ./cmd/webapi --web-api-host :8080 --db-filename mydata.db
```

> **Cloud / remote server note:**
```bash
go run ./cmd/webapi --web-api-host :3000 --db-filename mydata.db
```

### 3. Start the frontend

```bash
cd webui
yarn install
```

**Development mode** (hot-reload, proxies API to localhost:3000):
```bash
yarn run vite dev
```
Open **http://localhost:5173**

**Production build** (what the evaluator uses):
```bash
yarn run vite build --mode production
yarn run vite preview --host 0.0.0.0 --port 4173 --strictPort
```
Open **http://localhost:4173**

> **Cloud / remote server note:** edit `webui/vite.config.js` and replace `localhost:3000` in `__API_URL__` with your server's public IP before building. Also open ports 3000 and 4173 in your firewall/security group.
```bash
yarn run vite dev --host 0.0.0.0
```


---
## Start with Docker

### 1. Create Network
```bash
docker network create wasanet 2>/dev/null || true
```

### 2. Start the backend
Build:
```bash
docker build -t wasatext-backend -f Dockerfile.backend .
```
Run:
```bash
docker run -d \
  --name backend \
  --network wasanet \
  -p 3000:3000 \
  wasatext-backend
```

### 3. Start the frontend
Build:
```bash
docker build \
  --build-arg VITE_API_URL=http://localhost:3000 \
  -t wasatext-frontend \
  -f Dockerfile.frontend .
```
Or with Cloud / remote server:
```bash
  docker build --build-arg VITE_API_URL=http://192.168.1.6:3000 -t wasatext-frontend -f Dockerfile.frontend .

  docker build --build-arg VITE_API_URL=http://10.10.64.200:3000 -t wasatext-frontend -f Dockerfile.frontend .
```

Run:
```bash
docker run -d \
  --name frontend \
  --network wasanet \
  -p 5173:80 \
  wasatext-frontend
```
Open **http://localhost:5173**

Or with Cloud / remote server:
```bash
docker run -d --name frontend --network wasanet -p 192.168.1.6:5173:80 wasatext-frontend

docker run -d --name frontend --network wasanet -p 10.10.64.200:5173:80 wasatext-frontend
```
Open **http://192.168.1.6:5173**

Open **http://10.10.64.200:5173**

### 4. Remove containers
```bash
docker rm -f frontend backend
```
---

## Project Structure

```
wasatext/
├── cmd/
│   └── webapi/                  # Backend entry point
│       ├── main.go              # Server bootstrap, graceful shutdown
│       ├── cors.go              # CORS middleware (allow-all origins, MaxAge 1s)
│       ├── load-configuration.go # CLI flags / env var config
│       └── register-web-ui.go  # Serve compiled Vue app as static files
│
├── doc/
│   └── api.yaml
│
├── service/
│   ├── api/                     # HTTP API layer
│   │   ├── api.go               # Router interface + constructor
│   │   ├── api-handler.go       # Route registration (all endpoints in one place)
│   │   ├── api-context-wrapper.go # Per-request UUID + logger injection
│   │   ├── auth.go              # Bearer token extraction helper
│   │   ├── login.go             # POST /session  (doLogin)
│   │   ├── user.go              # PUT  /users/:id/username, /photo; GET /users
│   │   ├── conversation.go      # POST/GET /conversations, GET/POST /conversations/:id/messages
│   │   ├── message.go           # DELETE/forward/react on individual messages
│   │   ├── group.go             # POST /groups, add/leave/rename/photo
│   │   ├── liveness.go          # GET /liveness (health check)
│   │   └── reqcontext/          # RequestContext struct (logger + request ID)
│   │
│   └── database/                # Data persistence layer (SQLite)
│       ├── database.go          # AppDatabase interface + schema creation
│       ├── user.go              # User CRUD (create, get, update username/photo)
│       ├── conversation.go      # Conversation + Message types; fetch/read logic
│       ├── message.go           # Send, soft-delete, forward, reactions
│       └── group.go             # Group create/manage (add, leave, rename, photo)
│
├── webui/                       # Vue 3 frontend
│   ├── vite.config.js           # Vite config: sets __API_URL__ at build time
│   └── src/
│       ├── main.js              # App bootstrap: registers axios, global components
│       ├── App.vue              # Root component (just <RouterView />)
│       ├── router/index.js      # Vue Router: / → LoginView, /conversations → ConversationsView
│       ├── services/axios.js    # Axios instance with baseURL = __API_URL__
│       ├── views/
│       │   ├── LoginView.vue        # Login / register screen
│       │   └── ConversationsView.vue # Main chat UI (all features in one page)
│       └── components/
│           ├── ErrorMsg.vue         # Red alert box for error messages
│           └── LoadingSpinner.vue   # Spinner component
│
├── go.mod
├── go.sum
├── Dockerfile.backend
└── Dockerfile.frontend
```

---

## API Reference

All endpoints (except `/session` and `/liveness`) require:

```
Authorization: Bearer <userID>
```

| Method | Path                                                                                             | Handler              | Description                               |
| ------ | ------------------------------------------------------------------------------------------------ | -------------------- | ----------------------------------------- |
| POST   | `/session`                                                                                       | `doLogin`            | Login or register by username             |
| PATCH  | `/users/{identifier}/username`                                                                   | `setMyUserName`      | Change display name                       |
| PATCH  | `/users/{identifier}/photo`                                                                      | `setMyPhoto`         | Upload profile photo (multipart)          |
| GET    | `/users`                                                                                         | `getListUsers`       | List all users                            |
| POST   | `/users/{identifier}/conversations`                                                              | `createConversation` | Get or create a direct conversation       |
| GET    | `/users/{identifier}/conversations`                                                              | `getMyConversations` | List my conversations                     |
| GET    | `/users/{identifier}/conversations/{conversationId}`                                             | `getConversation`    | Get a conversation and its messages       |
| POST   | `/users/{identifier}/conversations/{conversationId}/messages`                                    | `sendMessage`        | Send a message                            |
| DELETE | `/users/{identifier}/conversations/{conversationId}/messages/{messageId}`                        | `deleteMessage`      | Delete own message                        |
| POST   | `/users/{identifier}/conversations/{conversationId}/messages/{messageId}/forward`                | `forwardMessage`     | Forward a message to another conversation |
| POST   | `/users/{identifier}/conversations/{conversationId}/messages/{messageId}/reactions`              | `commentMessage`     | Add a reaction to a message               |
| GET    | `/users/{identifier}/conversations/{conversationId}/messages/{messageId}/reactions`              | `getMessageComments` | Get all reactions for a message           |
| DELETE | `/users/{identifier}/conversations/{conversationId}/messages/{messageId}/reactions/{reactionId}` | `uncommentMessage`   | Remove a reaction from a message          |
| POST   | `/users/{identifier}/conversations/{conversationId}/add`                                         | `addToGroup`         | Add a user to a group conversation        |
| POST   | `/users/{identifier}/conversations/{conversationId}/leave`                                       | `leaveGroup`         | Leave a group conversation                |
| PATCH  | `/users/{identifier}/conversations/{conversationId}/name`                                        | `setGroupName`       | Rename a group conversation               |
| PATCH  | `/users/{identifier}/conversations/{conversationId}/photo`                                       | `setGroupPhoto`      | Upload group photo (multipart)            |


---
