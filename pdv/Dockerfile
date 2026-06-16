FROM mcr.microsoft.com/playwright:v1.50.1-noble

WORKDIR /pdv

COPY package.json package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install --no-audit --no-fund; fi

COPY . .

ENTRYPOINT ["npx", "playwright", "test"]
CMD []
