# Frontend InvenTrack (Next.js) — build multi-tahap.
# NEXT_PUBLIC_API_URL adalah variabel SISI BROWSER: nilainya harus alamat API
# yang bisa dijangkau browser pengguna (default http://localhost:8080 untuk
# deployment satu mesin/laptop; ganti dengan domain API bila dipisah).
FROM node:20-alpine AS deps
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci

FROM node:20-alpine AS build
WORKDIR /src
ARG NEXT_PUBLIC_API_URL=http://localhost:8080
ENV NEXT_PUBLIC_API_URL=$NEXT_PUBLIC_API_URL
COPY --from=deps /src/node_modules ./node_modules
COPY . .
RUN npm run build

FROM node:20-alpine AS run
WORKDIR /src
ENV NODE_ENV=production
COPY --from=build /src/.next ./.next
COPY --from=build /src/node_modules ./node_modules
COPY --from=build /src/package.json ./package.json
EXPOSE 3000
CMD ["npx", "next", "start", "-p", "3000"]
