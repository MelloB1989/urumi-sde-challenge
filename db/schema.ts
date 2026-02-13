import {
  pgTable,
  varchar,
  timestamp,
  integer,
  text,
  json,
  boolean,
  index,
  real,
} from "drizzle-orm/pg-core";

export const users = pgTable("users", {
  id: varchar("id").primaryKey().notNull(),
  first_name: varchar("first_name").notNull(),
  last_name: varchar("last_name").notNull(),
  email: varchar("email").unique().notNull(),
  password: varchar("password").notNull(),
  role: varchar("role").default("user"), // "user", "admin", "auditor"
  plan: varchar("plan").default("basic"),
  created_at: timestamp("created_at").defaultNow().notNull(),
  updated_at: timestamp("updated_at").defaultNow().notNull(),
});

export const stores = pgTable("stores", {
  id: varchar("id").primaryKey().notNull(),
  user_id: varchar("user_id").notNull(),
  name: varchar("name").notNull(),
  namespace: varchar("namespace").notNull(),
  helm_release: varchar("helm_release").notNull(),
  version: varchar("version").notNull(),
  plan: varchar("plan").notNull(),
  status: varchar("status").notNull(),
  error_message: varchar("error_message").notNull(),
  created_at: timestamp("created_at").defaultNow().notNull(),
  updated_at: timestamp("updated_at").defaultNow().notNull(),
});

export const audit_logs = pgTable("audit_logs", {
  id: varchar("id").primaryKey().notNull(),
  entity_type: varchar("entity_type").notNull(), //"user", "admin", "sys:provisioner"
  entity_id: varchar("entity_id").notNull(),
  action: varchar("action").notNull(),
  details: json("details").default({}).notNull(),
  created_at: timestamp("created_at").defaultNow().notNull(),
});
