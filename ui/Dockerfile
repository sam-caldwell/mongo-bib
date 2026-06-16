FROM node:22-alpine

WORKDIR /ui

COPY package.json package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install --no-audit --no-fund; fi

COPY . .

EXPOSE 5173

# --host so the dev server is reachable from the host and sibling containers.
CMD ["npx", "vite", "--host", "0.0.0.0", "--port", "5173"]
