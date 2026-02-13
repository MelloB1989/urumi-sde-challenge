import { Fragment, useEffect, useState } from "react";
import { api } from "../api/client";
import type { AdminStoreDetails, QueueStats, Store } from "../types";
import { Loader2 } from "lucide-react";
import { cn } from "../lib/utils";

export function AdminDashboard() {
  const [stats, setStats] = useState<QueueStats | null>(null);
  const [stores, setStores] = useState<Store[]>([]);
  const [loading, setLoading] = useState(true);
  const [selectedStoreId, setSelectedStoreId] = useState<string | null>(null);
  const [storeDetails, setStoreDetails] = useState<AdminStoreDetails | null>(
    null,
  );
  const [detailsLoading, setDetailsLoading] = useState(false);
  const [detailsError, setDetailsError] = useState<string | null>(null);

  const failureReasonCopy = (reason?: string) => {
    if (!reason) return "";
    switch (reason) {
      case "provisioning_timeout":
        return "Provisioning timed out. Please try again.";
      case "quota_exceeded":
        return "User quota reached. Delete a store or upgrade the plan.";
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

  const fetchData = async () => {
    try {
      const [statsRes, storesRes] = await Promise.all([
        api.get("/admin/queue/stats"),
        api.get("/admin/stores"),
      ]);
      setStats(statsRes.data);
      const failureReasons = storesRes.data?.failure_reasons || {};
      const storesData = storesRes.data?.stores || [];
      const hydratedStores = storesData.map((store: Store) => ({
        ...store,
        failure_reason: store.failure_reason || failureReasons[store.id],
      }));
      setStores(hydratedStores);
    } catch (error) {
      console.error("Failed to fetch admin data", error);
    } finally {
      setLoading(false);
    }
  };

  const handleViewDetails = async (id: string) => {
    if (selectedStoreId === id) {
      setSelectedStoreId(null);
      setStoreDetails(null);
      setDetailsError(null);
      return;
    }
    setSelectedStoreId(id);
    setDetailsLoading(true);
    setDetailsError(null);
    try {
      const response = await api.get(`/admin/stores/${id}`);
      setStoreDetails(response.data);
    } catch (error) {
      console.error("Failed to fetch store details", error);
      setStoreDetails(null);
      setDetailsError("Failed to load store details");
    } finally {
      setDetailsLoading(false);
    }
  };

  useEffect(() => {
    fetchData();
    const interval = setInterval(fetchData, 50000);
    return () => clearInterval(interval);
  }, []);

  if (loading) {
    return (
      <div className="flex justify-center items-center h-64">
        <Loader2 className="w-8 h-8 animate-spin text-indigo-600" />
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-semibold text-gray-900">Admin Overview</h1>

      {stats && (
        <div className="grid grid-cols-1 gap-5 sm:grid-cols-5">
          <div className="bg-white overflow-hidden shadow rounded-lg">
            <div className="px-4 py-5 sm:p-6">
              <dt className="text-sm font-medium text-gray-500 truncate">
                Queue Length
              </dt>
              <dd className="mt-1 text-3xl font-semibold text-gray-900">
                {stats.queue_length}
              </dd>
            </div>
          </div>
          <div className="bg-white overflow-hidden shadow rounded-lg">
            <div className="px-4 py-5 sm:p-6">
              <dt className="text-sm font-medium text-gray-500 truncate">
                Processing
              </dt>
              <dd className="mt-1 text-3xl font-semibold text-indigo-600">
                {stats.processing_count}
              </dd>
            </div>
          </div>
          <div className="bg-white overflow-hidden shadow rounded-lg">
            <div className="px-4 py-5 sm:p-6">
              <dt className="text-sm font-medium text-gray-500 truncate">
                Active Stores
              </dt>
              <dd className="mt-1 text-3xl font-semibold text-green-600">
                {stats.stores_active}
              </dd>
            </div>
          </div>
          <div className="bg-white overflow-hidden shadow rounded-lg">
            <div className="px-4 py-5 sm:p-6">
              <dt className="text-sm font-medium text-gray-500 truncate">
                Provisioning
              </dt>
              <dd className="mt-1 text-3xl font-semibold text-yellow-600">
                {stats.stores_provisioning}
              </dd>
            </div>
          </div>
          <div className="bg-white overflow-hidden shadow rounded-lg">
            <div className="px-4 py-5 sm:p-6">
              <dt className="text-sm font-medium text-gray-500 truncate">
                Failed
              </dt>
              <dd className="mt-1 text-3xl font-semibold text-red-600">
                {stats.stores_failed}
              </dd>
            </div>
          </div>
        </div>
      )}

      <h2 className="text-xl font-semibold text-gray-900 mt-8">All Stores</h2>
      <div className="bg-white shadow overflow-hidden sm:rounded-md">
        <div className="overflow-x-auto">
          <table className="min-w-full divide-y divide-gray-200">
            <thead className="bg-gray-50">
              <tr>
                <th
                  scope="col"
                  className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider"
                >
                  ID
                </th>
                <th
                  scope="col"
                  className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider"
                >
                  Name
                </th>
                <th
                  scope="col"
                  className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider"
                >
                  User ID
                </th>
                <th
                  scope="col"
                  className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider"
                >
                  Status
                </th>
                <th
                  scope="col"
                  className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider"
                >
                  Plan
                </th>
                <th
                  scope="col"
                  className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider"
                >
                  Created
                </th>
                <th
                  scope="col"
                  className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider"
                >
                  Details
                </th>
              </tr>
            </thead>
            <tbody className="bg-white divide-y divide-gray-200">
              {stores.map((store) => (
                <Fragment key={store.id}>
                  <tr>
                    <td className="px-6 py-4 whitespace-nowrap text-sm text-gray-500">
                      {store.id}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap text-sm font-medium text-gray-900">
                      {store.name}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap text-sm text-gray-500">
                      {store.user_id}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap">
                      <span
                        className={cn(
                          "px-2 inline-flex text-xs leading-5 font-semibold rounded-full",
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
                      {store.status === "failed" && store.failure_reason && (
                        <div className="mt-2 text-xs text-amber-700">
                          {failureReasonCopy(store.failure_reason)}{" "}
                          <span className="text-amber-600">
                            ({store.failure_reason})
                          </span>
                        </div>
                      )}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap text-sm text-gray-500">
                      {store.plan}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap text-sm text-gray-500">
                      {new Date(store.created_at).toLocaleDateString()}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap text-sm">
                      <button
                        onClick={() => handleViewDetails(store.id)}
                        className="text-indigo-600 hover:text-indigo-800"
                      >
                        {selectedStoreId === store.id ? "Hide" : "View"}
                      </button>
                    </td>
                  </tr>
                  {selectedStoreId === store.id && (
                    <tr>
                      <td
                        colSpan={7}
                        className="px-6 py-4 bg-gray-50 text-sm text-gray-700"
                      >
                        {detailsLoading ? (
                          <div className="flex items-center gap-2 text-gray-500">
                            <Loader2 className="w-4 h-4 animate-spin" />
                            Loading details...
                          </div>
                        ) : detailsError ? (
                          <div className="text-red-600">{detailsError}</div>
                        ) : storeDetails ? (
                          <div className="space-y-3">
                            {storeDetails.failure_reason && (
                              <div className="rounded border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800">
                                Failure reason:{" "}
                                {failureReasonCopy(storeDetails.failure_reason)}{" "}
                                <span className="text-amber-700">
                                  ({storeDetails.failure_reason})
                                </span>
                              </div>
                            )}
                            <div className="space-y-1">
                              <div className="font-medium text-gray-900">
                                Storefront URL
                              </div>
                              {storeDetails.urls.storefront ? (
                                <a
                                  href={storeDetails.urls.storefront}
                                  target="_blank"
                                  rel="noreferrer"
                                  className="text-indigo-600 hover:underline"
                                >
                                  {storeDetails.urls.storefront}
                                </a>
                              ) : (
                                <div className="text-gray-400">
                                  Not available
                                </div>
                              )}
                            </div>
                            <div className="space-y-1">
                              <div className="font-medium text-gray-900">
                                Admin URL
                              </div>
                              {storeDetails.urls.admin ? (
                                <a
                                  href={storeDetails.urls.admin}
                                  target="_blank"
                                  rel="noreferrer"
                                  className="text-indigo-600 hover:underline"
                                >
                                  {storeDetails.urls.admin}
                                </a>
                              ) : (
                                <div className="text-gray-400">
                                  Not available
                                </div>
                              )}
                            </div>
                            <div className="space-y-1">
                              <div className="font-medium text-gray-900">
                                Admin Credentials
                              </div>
                              <div className="text-gray-700">
                                Email:{" "}
                                <span className="font-mono">
                                  {storeDetails.admin_credentials.email ||
                                    "Not available"}
                                </span>
                              </div>
                              <div className="text-gray-700">
                                Password:{" "}
                                <span className="font-mono">
                                  {storeDetails.admin_credentials.password ||
                                    "Not available"}
                                </span>
                              </div>
                            </div>
                          </div>
                        ) : (
                          <div className="text-gray-500">
                            No details available
                          </div>
                        )}
                      </td>
                    </tr>
                  )}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
