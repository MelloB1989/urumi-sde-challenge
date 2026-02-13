export type UserRole = "admin" | "user" | "auditor";

export interface User {
  id: string;
  first_name: string;
  last_name: string;
  email: string;
  role: UserRole;
  plan: "basic" | "pro";
  created_at: string;
  updated_at: string;
}

export interface Store {
  id: string;
  user_id: string;
  name: string;
  namespace: string;
  helm_release: string;
  version: string;
  plan: "basic" | "pro";
  status:
    | "pending"
    | "provisioning"
    | "active"
    | "upgrading"
    | "rolling_back"
    | "deleting"
    | "deleted"
    | "failed";
  error_message: string;
  failure_reason?: string;
  created_at: string;
  updated_at: string;
}

export interface StoreUrls {
  admin: string;
  storefront: string;
}

export interface AdminCredentials {
  email: string;
  password: string;
}

export interface AdminStoreDetails {
  store: Store;
  locked: boolean;
  logs: string[];
  urls: StoreUrls;
  admin_credentials: AdminCredentials;
  failure_reason?: string;
}

export interface UserStoreDetails {
  store: Store;
  urls: StoreUrls;
  admin_credentials: AdminCredentials;
  failure_reason?: string;
}

export interface UserQuota {
  used: number;
  max: number;
  remaining: number;
  cpu_total?: string;
  memory_total?: string;
  used_stores?: number;
  cpu_used?: string;
  memory_used?: string;
}

export interface AuditLog {
  id: string;
  entity_type: string;
  entity_id: string;
  action: string;
  details: string;
  created_at: string;
}

export interface QueueStats {
  queue_length: number;
  processing_count: number;
  stores_active: number;
  stores_provisioning: number;
  stores_failed: number;
}

export interface LoginResponse {
  token: string;
  user: User;
}

export interface CreateStoreRequest {
  name: string;
  plan: "basic" | "pro";
  version?: string;
}

export interface UpgradeStoreRequest {
  version: string;
  values?: Record<string, any>;
}

export interface CreateUserRequest {
  email: string;
  password: string;
  role: UserRole;
  name: string;
  plan?: "basic" | "pro";
}

export interface UpdateUserRequest {
  email: string;
  password: string;
  role: UserRole;
  name: string;
  plan?: "basic" | "pro";
}
