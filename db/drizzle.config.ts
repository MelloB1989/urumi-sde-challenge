import type { Config } from "drizzle-kit";

const hasDbEnv =
  process.env.DB_HOST &&
  process.env.DB_USER &&
  process.env.DB_PASSWORD &&
  process.env.DB_NAME &&
  process.env.DB_PORT;

export default {
  schema: "./schema.ts",
  out: "./drizzle",
  dialect: "postgresql",
  dbCredentials: hasDbEnv
    ? {
        host: process.env.DB_HOST!,
        user: process.env.DB_USER!,
        password: process.env.DB_PASSWORD!,
        database: process.env.DB_NAME!,
        port: Number(process.env.DB_PORT!),
        // When connecting via tunnel (localhost), we need to skip hostname verification
        // since the certificate is for the Azure hostname, not localhost
        ssl:
          process.env.DB_SSL === "true" ? { rejectUnauthorized: false } : false,
      }
    : {
        host: "localhost",
        user: "placeholder",
        password: "placeholder",
        database: "placeholder",
        port: 5432,
        ssl: false,
      },
} satisfies Config;
