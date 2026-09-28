import { bucket, defineRailway, github, postgres, preserve, project, ref, service, volume } from "railway/iac";

export default defineRailway(() => {
  const Onsite = github("Osireg17/Onsite", { checkSuites: false, rootDirectory: "/server" });
  const OnsiteRoot = github("Osireg17/Onsite", { checkSuites: false, rootDirectory: "/" });

  const Postgres = postgres("Postgres", { region: "europe-west4-drams3a" });
  Postgres.networking = { privateNetworkEndpoint: "postgres", tcpProxies: { "5432": {} } };
  const postgresVolume = volume("postgres-volume", { alerts: { usage: { "100": {}, "80": {}, "95": {} } }, allowOnlineResize: true, region: "europe-west4-drams3a", sizeMB: 5000 });
  const OnsiteDevBucket = bucket("Onsite-Dev-Bucket", { region: "ams" });
  const API = service("API", {
    source: Onsite,
    build: "go build -o out ./cmd/api",
    start: "./out",
    healthcheck: "/health",
    deploy: { restartPolicyType: "ON_FAILURE", restartPolicyMaxRetries: 10 },
    replicas: { "europe-west4-drams3a": 1 },
    networking: { privateNetworkEndpoint: "onsite" },
    env: { AWS_ACCESS_KEY_ID: preserve(), AWS_DEFAULT_REGION: preserve(), AWS_ENDPOINT_URL: preserve(), AWS_S3_BUCKET_NAME: preserve(), AWS_SECRET_ACCESS_KEY: preserve(), CLERK_SECRET_KEY: preserve(), DATABASE_PUBLIC_URL: preserve(), DATABASE_URL: preserve(), JUDGE0_API_KEY: preserve(), JUDGE0_BASE_URL: preserve(), OPENAI_MODEL: preserve(), PGDATA: preserve(), PGDATABASE: preserve(), PGHOST: preserve(), PGPASSWORD: preserve(), PGPORT: preserve(), PGUSER: preserve(), POSTGRES_DB: preserve(), POSTGRES_PASSWORD: preserve(), POSTGRES_USER: preserve(), RAILWAY_DEPLOYMENT_DRAINING_SECONDS: preserve(), SSL_CERT_DAYS: preserve() },
  });
  const Generator = service("Generator", {
    source: Onsite,
    build: "go build -o out ./cmd/generator",
    start: "./out",
    healthcheck: "/health",
    deploy: { restartPolicyType: "ON_FAILURE", restartPolicyMaxRetries: 10 },
    replicas: { "europe-west4-drams3a": 1 },
    networking: { privateNetworkEndpoint: "onsite-82f2" },
    env: { AWS_ACCESS_KEY_ID: preserve(), AWS_DEFAULT_REGION: preserve(), AWS_ENDPOINT_URL: preserve(), AWS_S3_BUCKET_NAME: preserve(), AWS_SECRET_ACCESS_KEY: preserve(), CLERK_SECRET_KEY: preserve(), DATABASE_PUBLIC_URL: preserve(), DATABASE_URL: preserve(), GEMINI_API_KEY: preserve(), JUDGE0_API_KEY: preserve(), JUDGE0_BASE_URL: preserve(), LANGFUSE_PUBLIC_KEY: preserve(), LANGFUSE_SECRET_KEY: preserve(), OPENAI_API_KEY: preserve(), PGDATA: preserve(), PGDATABASE: preserve(), PGHOST: preserve(), PGPASSWORD: preserve(), PGPORT: preserve(), PGUSER: preserve(), POSTGRES_DB: preserve(), POSTGRES_PASSWORD: preserve(), POSTGRES_USER: preserve(), RAILWAY_DEPLOYMENT_DRAINING_SECONDS: preserve(), SSL_CERT_DAYS: preserve(), OPENAI_MODEL: preserve() },
  });

  const Admin = service("Admin", {
    source: Onsite,
    build: "go build -o out ./cmd/admin",
    start: "./out",
    healthcheck: "/health",
    deploy: { restartPolicyType: "ON_FAILURE", restartPolicyMaxRetries: 10 },
    replicas: { "europe-west4-drams3a": 1 },
    env: {
      CLERK_SECRET_KEY: API.env.CLERK_SECRET_KEY,
      DATABASE_URL: Postgres.env.DATABASE_URL,
      GENERATOR_URL: "http://${{Generator.RAILWAY_PRIVATE_DOMAIN}}:3001",
      ADMIN_USER_IDS: preserve(),
      PORT: "3002",
    },
  });

  const Web = service("web", {
    source: OnsiteRoot,
    build: { builder: "DOCKERFILE", dockerfilePath: "Dockerfile" },
    healthcheck: "/health",
    deploy: { restartPolicyType: "ON_FAILURE", restartPolicyMaxRetries: 10 },
    replicas: { "europe-west4-drams3a": 1 },
    env: {
      API_PRIVATE_DOMAIN: ref(API, "RAILWAY_PRIVATE_DOMAIN"),
      API_PRIVATE_PORT: "3000",
      ADMIN_PRIVATE_DOMAIN: ref(Admin, "RAILWAY_PRIVATE_DOMAIN"),
      ADMIN_PRIVATE_PORT: "3002",
      VITE_API_BASE_URL: preserve(),
      VITE_CLERK_PUBLISHABLE_KEY: preserve(),
    },
  });

  return project("Onsite", {
    resources: [Postgres, API, Generator, Admin, postgresVolume, OnsiteDevBucket, Web],
  });
});
