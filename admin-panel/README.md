# Atelýam admin paneli

React + TypeScript kaynak kodu `src/` içindedir. Panel, `backend/backend-go/`
altındaki Go API'yi kullanır. Kök klasörden Docker Compose ile başlatın:

```sh
docker compose up -d db api admin
```

Panel: <http://localhost:5173/>. Yerel derleme kontrolü:

```sh
cd admin-panel && npm run build
```

Vite, Docker içindeki `/api` ve `/media` isteklerini `api:8080` servisine yönlendirir.
