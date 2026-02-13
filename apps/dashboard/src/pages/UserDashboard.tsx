import React, { useEffect, useRef, useState } from "react";
import { api } from "../api/client";
import type { Store, UserStoreDetails, UserQuota } from "../types";
import {
  Loader2,
  Plus,
  Terminal,
  RefreshCw,
  Trash2,
  ArrowUpCircle,
} from "lucide-react";
import { format } from "date-fns";
import { cn } from "../lib/utils";

export function UserDashboard() {
  const [stores, setStores] = useState<Store[]>([]);
  const [loading, setLoading] = useState(true);
  const [createModalOpen, setCreateModalOpen] = useState(false);
  const [logsModalOpen, setLogsModalOpen] = useState<{
    open: boolean;
    storeId: string | null;
    logs: string[];
  }>({
    open: false,
    storeId: null,
    logs: [],
  });
  const [logsLoading, setLogsLoading] = useState(false);
  const [detailsModalOpen, setDetailsModalOpen] = useState<{
    open: boolean;
    storeId: string | null;
    details: UserStoreDetails | null;
  }>({
    open: false,
    storeId: null,
    details: null,
  });
  const [detailsLoading, setDetailsLoading] = useState(false);
  const [detailsError, setDetailsError] = useState<string | null>(null);
  const [quota, setQuota] = useState<UserQuota | null>(null);
  const wsRef = useRef<WebSocket | null>(null);

  const failureReasonCopy = (reason?: string) => {
    if (!reason) return "";
    switch (reason) {
      case "provisioning_timeout":
        return "Provisioning timed out. Please try again.";
      case "quota_exceeded":
        return "You’ve reached your store quota. Delete a store or upgrade your plan.";
      case "rate_limited":
        return "Too many requests. Please wait a moment and try again.";
      case "helm_upgrade_failed":
        return "Helm upgrade failed. Check logs for details.";
      case "helm_install_failed":
        return "Helm install failed. Check logs for details.";
      case "helm_rollback_failed":
        return "Helm rollback failed. Check logs for details.";
      case "helm_uninstall_failed":
        return "Helm uninstall failed. Check logs for details.";
      case "medusa_setup_failed":
        return "Medusa setup failed. Check provisioning logs.";
      case "namespace_error":
        return "Namespace setup failed. Contact support.";
      case "enqueue_failed":
        return "Failed to enqueue provisioning job. Try again.";
      default:
        return "Provisioning failed. Check logs for details.";
    }
  };

  const fetchQuota = async () => {
    try {
      const response = await api.get("/stores/quota");
      setQuota(response.data);
    } catch (error) {
      console.error("Failed to fetch quota", error);
    }
  };

  useEffect(() => {
    if (!logsModalOpen.open || !logsModalOpen.storeId) {
      if (wsRef.current) {
        wsRef.current.close();
        wsRef.current = null;
      }
      return;
    }

    const baseUrl = api.defaults.baseURL || "";
    if (!baseUrl) {
      return;
    }

    const token = localStorage.getItem("token") || "";
    const wsBase = baseUrl.replace(/^http/, "ws").replace(/\/v1\/?$/, "");
    const wsUrl = `${wsBase}/ws/stores/${logsModalOpen.storeId}${
      token ? `?token=${encodeURIComponent(token)}` : ""
    }`;

    const ws = new WebSocket(wsUrl);
    wsRef.current = ws;

    ws.onmessage = (event) => {
      try {
        const msg = JSON.parse(event.data);
        if (msg?.payload) {
          setLogsModalOpen((prev) => ({
            ...prev,
            logs: [...prev.logs, msg.payload],
          }));
        }
      } catch {
        setLogsModalOpen((prev) => ({
          ...prev,
          logs: [...prev.logs, event.data],
        }));
      }
    };

    ws.onclose = () => {
      if (wsRef.current === ws) {
        wsRef.current = null;
      }
    };

    return () => {
      ws.close();
    };
  }, [logsModalOpen.open, logsModalOpen.storeId]);

  const fetchStores = async () => {
    try {
      const response = await api.get("/stores");
      const failureReasons = response.data?.failure_reasons || {};
      const storesData = response.data?.stores || [];
      const hydratedStores = storesData.map((store: Store) => ({
        ...store,
        failure_reason: store.failure_reason || failureReasons[store.id],
      }));
      setStores(hydratedStores);
    } catch (error) {
      console.error("Failed to fetch stores", error);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchStores();
    fetchQuota();
    const interval = setInterval(() => {
      fetchStores();
      fetchQuota();
    }, 40000);
    return () => clearInterval(interval);
  }, []);

  const handleCreateStore = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const formData = new FormData(e.currentTarget);
    const name = formData.get("name") as string;
    const plan = formData.get("plan") as "basic" | "pro";

    try {
      const response = await api.post("/stores", { name, plan });
      const storeId = response.data?.store?.id as string | undefined;
      setCreateModalOpen(false);
      fetchStores();
      if (storeId) {
        setLogsLoading(true);
        setLogsModalOpen({ open: true, storeId, logs: [] });
        try {
          const logsResponse = await api.get(`/stores/${storeId}/logs`);
          setLogsModalOpen({
            open: true,
            storeId,
            logs: logsResponse.data.logs || [],
          });
        } catch (error) {
          console.error("Failed to fetch logs", error);
        } finally {
          setLogsLoading(false);
        }
      }
    } catch (error) {
      console.error("Failed to create store", error);
      const status = (error as any)?.response?.status as number | undefined;
      const message =
        (error as any)?.response?.data?.error ||
        (error as any)?.response?.data?.details ||
        "Failed to create store";
      if (
        status === 403 &&
        typeof message === "string" &&
        message.includes("quota")
      ) {
        alert("Store quota reached. Delete a store or upgrade your plan.");
      } else if (status === 429) {
        const retryAfter = (error as any)?.response?.data?.retry_after;
        alert(
          `Rate limit exceeded. Try again${retryAfter ? ` in ${Math.ceil(retryAfter)}s` : ""}.`,
        );
      } else {
        alert(message);
      }
    }
  };

  const handleDeleteStore = async (id: string) => {
    if (!confirm("Are you sure you want to delete this store?")) return;
    try {
      await api.delete(`/stores/${id}`);
      fetchStores();
    } catch (error) {
      console.error("Failed to delete store", error);
      alert("Failed to delete store");
    }
  };

  const handleUpgradeStore = async (id: string) => {
    const version = prompt("Enter version to upgrade to (e.g., 0.2.0):");
    if (!version) return;

    try {
      await api.post(`/stores/${id}/upgrade`, { version });
      fetchStores();
    } catch (error) {
      console.error("Failed to upgrade store", error);
      alert("Failed to upgrade store");
    }
  };

  const handleRollbackStore = async (id: string) => {
    const revisionStr = prompt("Enter revision to rollback to (e.g., 1):");
    if (!revisionStr) return;
    const revision = parseInt(revisionStr, 10);
    if (isNaN(revision)) {
      alert("Invalid revision number");
      return;
    }

    try {
      await api.post(`/stores/${id}/rollback`, { revision });
      fetchStores();
    } catch (error) {
      console.error("Failed to rollback store", error);
      alert("Failed to rollback store");
    }
  };

  const handleViewLogs = async (id: string) => {
    setLogsLoading(true);
    setLogsModalOpen({ open: true, storeId: id, logs: [] });
    try {
      const response = await api.get(`/stores/${id}/logs`);
      setLogsModalOpen({ open: true, storeId: id, logs: response.data.logs });
    } catch (error) {
      console.error("Failed to fetch logs", error);
    } finally {
      setLogsLoading(false);
    }
  };

  const handleViewDetails = async (id: string) => {
    setDetailsError(null);
    setDetailsLoading(true);
    setDetailsModalOpen({ open: true, storeId: id, details: null });
    try {
      const response = await api.get(`/stores/${id}`);
      setDetailsModalOpen({ open: true, storeId: id, details: response.data });
    } catch (error) {
      console.error("Failed to fetch store details", error);
      setDetailsError("Failed to load store details");
      setDetailsModalOpen({ open: true, storeId: id, details: null });
    } finally {
      setDetailsLoading(false);
    }
  };

  if (loading) {
    return (
      <div className="flex justify-center items-center h-64">
        <Loader2 className="w-8 h-8 animate-spin text-indigo-600" />
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex justify-between items-center">
        <h1 className="text-2xl font-semibold text-gray-900">My Stores</h1>
        <button
          onClick={() => setCreateModalOpen(true)}
          className="inline-flex items-center px-4 py-2 border border-transparent text-sm font-medium rounded-md shadow-sm text-white bg-indigo-600 hover:bg-indigo-700 focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-indigo-500"
        >
          <Plus className="w-4 h-4 mr-2" />
          Create Store
        </button>
      </div>

      {quota && (
        <div className="bg-white shadow rounded-lg p-4 flex items-center justify-between">
          <div>
            <div className="text-sm text-gray-500">Quota Status</div>
            <div className="text-lg font-semibold text-gray-900">
              {quota.used} used / {quota.max} max
            </div>
            <div className="text-sm text-gray-600">
              {quota.remaining} remaining
            </div>
            {(quota.cpu_total || quota.memory_total) && (
              <div className="text-sm text-gray-600">
                {quota.cpu_total ? `CPU total: ${quota.cpu_total}` : ""}
                {quota.cpu_total && quota.memory_total ? " · " : ""}
                {quota.memory_total
                  ? `Memory total: ${quota.memory_total}`
                  : ""}
              </div>
            )}
          </div>
          {quota.remaining <= 0 && (
            <div className="text-sm text-red-700 bg-red-50 px-3 py-1 rounded">
              Quota reached
            </div>
          )}
        </div>
      )}

      <div className="bg-white shadow overflow-hidden sm:rounded-md">
        <ul className="divide-y divide-gray-200">
          {stores.length === 0 ? (
            <li className="px-6 py-12 text-center text-gray-500">
              No stores found. Create one to get started.
            </li>
          ) : (
            stores.map((store) => (
              <li key={store.id}>
                <div className="px-4 py-4 sm:px-6">
                  <div className="flex items-center justify-between">
                    <div className="flex items-center">
                      <p className="text-sm font-medium text-indigo-600 truncate">
                        {store.name}
                      </p>
                      <span
                        className={cn(
                          "ml-2 px-2 inline-flex text-xs leading-5 font-semibold rounded-full",
                          {
                            "bg-green-100 text-green-800":
                              store.status === "active",
                            "bg-yellow-100 text-yellow-800": [
                              "pending",
                              "provisioning",
                              "upgrading",
                              "rolling_back",
                              "deleting",
                            ].includes(store.status),
                            "bg-red-100 text-red-800": [
                              "failed",
                              "deleted",
                            ].includes(store.status),
                          },
                        )}
                      >
                        {store.status}
                      </span>
                    </div>
                    <div className="ml-2 flex-shrink-0 flex space-x-2">
                      {store.status === "active" && (
                        <>
                          <button
                            onClick={() => handleUpgradeStore(store.id)}
                            className="p-1 text-gray-400 hover:text-gray-600"
                            title="Upgrade"
                          >
                            <ArrowUpCircle className="w-5 h-5" />
                          </button>
                          <button
                            onClick={() => handleRollbackStore(store.id)}
                            className="p-1 text-gray-400 hover:text-gray-600"
                            title="Rollback"
                          >
                            <RefreshCw className="w-5 h-5" />
                          </button>
                        </>
                      )}
                      <button
                        onClick={() => handleViewLogs(store.id)}
                        className="p-1 text-gray-400 hover:text-gray-600"
                        title="View Logs"
                      >
                        <Terminal className="w-5 h-5" />
                      </button>
                      <button
                        onClick={() => handleViewDetails(store.id)}
                        className="p-1 text-gray-400 hover:text-gray-600"
                        title="View Details"
                      >
                        Details
                      </button>
                      <button
                        onClick={() => handleDeleteStore(store.id)}
                        className="p-1 text-red-400 hover:text-red-600"
                        title="Delete"
                      >
                        <Trash2 className="w-5 h-5" />
                      </button>
                    </div>
                  </div>
                  <div className="mt-2 sm:flex sm:justify-between">
                    <div className="sm:flex">
                      <p className="flex items-center text-sm text-gray-500">
                        Plan: {store.plan}
                      </p>
                      <p className="mt-2 flex items-center text-sm text-gray-500 sm:mt-0 sm:ml-6">
                        Version: {store.version}
                      </p>
                      <p className="mt-2 flex items-center text-sm text-gray-500 sm:mt-0 sm:ml-6">
                        Namespace: {store.namespace}
                      </p>
                    </div>
                    <div className="mt-2 flex items-center text-sm text-gray-500 sm:mt-0">
                      <p>
                        Created{" "}
                        {format(
                          new Date(store.created_at),
                          "MMM d, yyyy HH:mm",
                        )}
                      </p>
                    </div>
                  </div>
                  {store.error_message && (
                    <div className="mt-2 text-sm text-red-600 bg-red-50 p-2 rounded">
                      Error: {store.error_message}
                    </div>
                  )}
                  {store.status === "failed" && store.failure_reason && (
                    <div className="mt-2 text-sm text-amber-700 bg-amber-50 p-2 rounded">
                      Failure reason: {failureReasonCopy(store.failure_reason)}{" "}
                      <span className="text-amber-600">
                        ({store.failure_reason})
                      </span>
                    </div>
                  )}
                </div>
              </li>
            ))
          )}
        </ul>
      </div>

      {detailsModalOpen.open && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div
            className="absolute inset-0 bg-gray-900/50"
            onClick={() =>
              setDetailsModalOpen({ open: false, storeId: null, details: null })
            }
          />
          <div className="relative w-full max-w-lg bg-white rounded-lg shadow-lg p-6 space-y-4">
            <div className="flex items-center justify-between">
              <h2 className="text-lg font-semibold text-gray-900">
                Store Details
              </h2>
              <button
                onClick={() =>
                  setDetailsModalOpen({
                    open: false,
                    storeId: null,
                    details: null,
                  })
                }
                className="text-gray-400 hover:text-gray-600"
              >
                Close
              </button>
            </div>

            {detailsLoading ? (
              <div className="flex items-center gap-2 text-gray-500">
                <Loader2 className="w-4 h-4 animate-spin" />
                Loading details...
              </div>
            ) : detailsError ? (
              <div className="text-red-600">{detailsError}</div>
            ) : detailsModalOpen.details ? (
              <div className="space-y-3">
                {detailsModalOpen.details.failure_reason && (
                  <div className="rounded border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800">
                    Failure reason:{" "}
                    {failureReasonCopy(detailsModalOpen.details.failure_reason)}{" "}
                    <span className="text-amber-700">
                      ({detailsModalOpen.details.failure_reason})
                    </span>
                  </div>
                )}
                <div className="space-y-1">
                  <div className="font-medium text-gray-900">
                    Storefront URL
                  </div>
                  {detailsModalOpen.details.urls.storefront ? (
                    <a
                      href={detailsModalOpen.details.urls.storefront}
                      target="_blank"
                      rel="noreferrer"
                      className="text-indigo-600 hover:underline"
                    >
                      {detailsModalOpen.details.urls.storefront}
                    </a>
                  ) : (
                    <div className="text-gray-400">Not available</div>
                  )}
                </div>
                <div className="space-y-1">
                  <div className="font-medium text-gray-900">Admin URL</div>
                  {detailsModalOpen.details.urls.admin ? (
                    <a
                      href={detailsModalOpen.details.urls.admin}
                      target="_blank"
                      rel="noreferrer"
                      className="text-indigo-600 hover:underline"
                    >
                      {detailsModalOpen.details.urls.admin}
                    </a>
                  ) : (
                    <div className="text-gray-400">Not available</div>
                  )}
                </div>
                <div className="space-y-1">
                  <div className="font-medium text-gray-900">
                    Admin Credentials
                  </div>
                  <div className="text-gray-700">
                    Email:{" "}
                    <span className="font-mono">
                      {detailsModalOpen.details.admin_credentials.email ||
                        "Not available"}
                    </span>
                  </div>
                  <div className="text-gray-700">
                    Password:{" "}
                    <span className="font-mono">
                      {detailsModalOpen.details.admin_credentials.password ||
                        "Not available"}
                    </span>
                  </div>
                </div>
              </div>
            ) : (
              <div className="text-gray-500">No details available</div>
            )}
          </div>
        </div>
      )}

      {/* Create Modal */}
      {createModalOpen && (
        // FIX 1: z-50 ensures the modal is always on top of other page content.
        // FIX 2: Use flex centering instead of the old inline-block + zero-width-space trick,
        //        which is unreliable and can cause the dialog to render off-screen.
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          {/* FIX 3: Backdrop is a sibling, not a parent of the dialog, so it never
              intercepts pointer events on the modal content. bg-black/60 replaces
              the nested opacity div that was swallowing clicks. */}
          <div
            className="absolute inset-0 bg-black/60"
            onClick={() => setCreateModalOpen(false)}
          />
          <div className="relative bg-white rounded-lg shadow-xl w-full max-w-lg">
            <form onSubmit={handleCreateStore}>
              <div className="px-6 pt-6 pb-4">
                <h3 className="text-lg leading-6 font-medium text-gray-900">
                  Create New Store
                </h3>
                <div className="mt-4 space-y-4">
                  <div>
                    <label
                      htmlFor="name"
                      className="block text-sm font-medium text-gray-700"
                    >
                      Store Name
                    </label>
                    <input
                      type="text"
                      name="name"
                      id="name"
                      required
                      className="mt-1 focus:ring-indigo-500 focus:border-indigo-500 block w-full shadow-sm sm:text-sm border-gray-300 rounded-md border p-2"
                    />
                  </div>
                  <div>
                    <label
                      htmlFor="plan"
                      className="block text-sm font-medium text-gray-700"
                    >
                      Plan
                    </label>
                    <select
                      name="plan"
                      id="plan"
                      className="mt-1 block w-full pl-3 pr-10 py-2 text-base border-gray-300 focus:outline-none focus:ring-indigo-500 focus:border-indigo-500 sm:text-sm rounded-md border"
                    >
                      <option value="basic">Basic</option>
                      <option value="pro">Pro</option>
                    </select>
                  </div>
                </div>
              </div>
              <div className="bg-gray-50 px-6 py-3 flex flex-row-reverse gap-2 rounded-b-lg">
                <button
                  type="submit"
                  className="inline-flex justify-center rounded-md border border-transparent shadow-sm px-4 py-2 bg-indigo-600 text-sm font-medium text-white hover:bg-indigo-700 focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-indigo-500"
                >
                  Create
                </button>
                <button
                  type="button"
                  onClick={() => setCreateModalOpen(false)}
                  className="inline-flex justify-center rounded-md border border-gray-300 shadow-sm px-4 py-2 bg-white text-sm font-medium text-gray-700 hover:bg-gray-50 focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-indigo-500"
                >
                  Cancel
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Logs Modal */}
      {logsModalOpen.open && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div
            className="absolute inset-0 bg-black/60"
            onClick={() => setLogsModalOpen({ ...logsModalOpen, open: false })}
          />
          <div className="relative bg-white rounded-lg shadow-xl w-full max-w-4xl">
            <div className="px-6 pt-6 pb-4">
              <h3 className="text-lg leading-6 font-medium text-gray-900">
                Provisioning Logs
              </h3>
              <div className="mt-4 bg-gray-900 rounded-md p-4 h-96 overflow-y-auto font-mono text-sm text-gray-100">
                {logsLoading ? (
                  <div className="flex justify-center items-center h-full">
                    <Loader2 className="w-8 h-8 animate-spin" />
                  </div>
                ) : logsModalOpen.logs.length === 0 ? (
                  <p className="text-gray-500 italic">No logs available</p>
                ) : (
                  logsModalOpen.logs.map((log, index) => (
                    <div key={index} className="whitespace-pre-wrap">
                      {log}
                    </div>
                  ))
                )}
              </div>
            </div>
            <div className="bg-gray-50 px-6 py-3 flex flex-row-reverse rounded-b-lg">
              <button
                type="button"
                onClick={() =>
                  setLogsModalOpen({ ...logsModalOpen, open: false })
                }
                className="inline-flex justify-center rounded-md border border-gray-300 shadow-sm px-4 py-2 bg-white text-sm font-medium text-gray-700 hover:bg-gray-50 focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-indigo-500"
              >
                Close
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
