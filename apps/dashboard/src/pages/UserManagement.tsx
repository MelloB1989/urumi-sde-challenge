import React, { useEffect, useState } from "react";
import { api } from "../api/client";
import type { User } from "../types";
import { Loader2, UserPlus, Trash2 } from "lucide-react";

export function UserManagement() {
  const [users, setUsers] = useState<
    Array<{
      user: User;
      quota?: {
        max_stores?: number;
        used_stores?: number;
        cpu_total?: string;
        memory_total?: string;
        cpu_used?: string;
        memory_used?: string;
      };
    }>
  >([]);
  const [loading, setLoading] = useState(true);
  const [createModalOpen, setCreateModalOpen] = useState(false);
  const [editModalOpen, setEditModalOpen] = useState(false);
  const [editEntry, setEditEntry] = useState<{
    user: User;
    quota?: {
      max_stores?: number;
      used_stores?: number;
      cpu_total?: string;
      memory_total?: string;
      cpu_used?: string;
      memory_used?: string;
    };
  } | null>(null);

  const quotaTotalsLabel = (
    plan?: string,
    quota?: {
      cpu_total?: string;
      memory_total?: string;
      cpu_used?: string;
      memory_used?: string;
    },
  ) => {
    if (
      quota?.cpu_used ||
      quota?.memory_used ||
      quota?.cpu_total ||
      quota?.memory_total
    ) {
      const usedCpu = quota?.cpu_used || "?";
      const usedMem = quota?.memory_used || "?";
      const totalCpu = quota?.cpu_total || "?";
      const totalMem = quota?.memory_total || "?";
      return `Used ${usedCpu} CPU / ${usedMem} · Total ${totalCpu} CPU / ${totalMem}`;
    }
    const maxStores = 5;
    const normalized = plan === "pro" ? "pro" : "basic";
    const cpuPerStore = normalized === "pro" ? 16 : 8;
    const memPerStoreGi = normalized === "pro" ? 24 : 12;
    const cpuTotal = cpuPerStore * maxStores;
    const memTotal = memPerStoreGi * maxStores;
    return `Total ${cpuTotal} CPU / ${memTotal}Gi`;
  };

  const fetchUsers = async () => {
    try {
      const response = await api.get("/admin/users");
      const data = response.data || [];
      const normalized = data.map((entry: any) =>
        entry?.user ? entry : { user: entry, quota: undefined },
      );
      setUsers(normalized);
    } catch (error) {
      console.error("Failed to fetch users", error);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchUsers();
  }, []);

  const handleCreateUser = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const formData = new FormData(e.currentTarget);
    const email = formData.get("email") as string;
    const password = formData.get("password") as string;
    const name = formData.get("name") as string;
    const role = formData.get("role") as string;
    const plan = formData.get("plan") as string;

    try {
      await api.post("/admin/users", { email, password, name, role, plan });
      setCreateModalOpen(false);
      fetchUsers();
    } catch (error) {
      console.error("Failed to create user", error);
      alert("Failed to create user");
    }
  };

  const handleDeleteUser = async (id: string) => {
    if (!confirm("Are you sure you want to delete this user?")) return;
    try {
      await api.delete(`/admin/users/${id}`);
      fetchUsers();
    } catch (error) {
      console.error("Failed to delete user", error);
      alert("Failed to delete user");
    }
  };

  const handleEditUser = (entry: {
    user: User;
    quota?: {
      max_stores?: number;
      used_stores?: number;
      cpu_total?: string;
      memory_total?: string;
      cpu_used?: string;
      memory_used?: string;
    };
  }) => {
    setEditEntry(entry);
    setEditModalOpen(true);
  };

  const handleUpdateUser = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!editEntry) return;
    const formData = new FormData(e.currentTarget);
    const email = formData.get("email") as string;
    const password = formData.get("password") as string;
    const name = formData.get("name") as string;
    const role = formData.get("role") as string;
    const plan = formData.get("plan") as string;

    try {
      await api.put(`/admin/users/${editEntry.user.id}`, {
        email,
        password,
        name,
        role,
        plan,
      });
      setEditModalOpen(false);
      setEditEntry(null);
      fetchUsers();
    } catch (error) {
      console.error("Failed to update user", error);
      alert("Failed to update user");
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
        <h1 className="text-2xl font-semibold text-gray-900">
          User Management
        </h1>
        <button
          onClick={() => setCreateModalOpen(true)}
          className="inline-flex items-center px-4 py-2 border border-transparent text-sm font-medium rounded-md shadow-sm text-white bg-indigo-600 hover:bg-indigo-700 focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-indigo-500"
        >
          <UserPlus className="w-4 h-4 mr-2" />
          Create User
        </button>
      </div>

      <div className="bg-white shadow overflow-hidden sm:rounded-md">
        <div className="overflow-x-auto">
          <table className="min-w-full divide-y divide-gray-200">
            <thead className="bg-gray-50">
              <tr>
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
                  Email
                </th>
                <th
                  scope="col"
                  className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider"
                >
                  Role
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
                  Quota (Used / Total)
                </th>
                <th
                  scope="col"
                  className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider"
                >
                  Actions
                </th>
              </tr>
            </thead>
            <tbody className="bg-white divide-y divide-gray-200">
              {users.map((entry) => {
                const user = entry.user;
                const quota = entry.quota;
                return (
                  <tr key={user.id}>
                    <td className="px-6 py-4 whitespace-nowrap text-sm font-medium text-gray-900">
                      {user.first_name} {user.last_name}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap text-sm text-gray-500">
                      {user.email}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap text-sm text-gray-500 capitalize">
                      {user.role}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap text-sm text-gray-500 capitalize">
                      {user.plan || "basic"}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap text-sm text-gray-500">
                      {quotaTotalsLabel(user.plan, quota)}
                    </td>
                    <td className="px-6 py-4 whitespace-nowrap text-sm text-gray-500">
                      <button
                        onClick={() => handleEditUser(entry)}
                        className="text-indigo-600 hover:text-indigo-900 mr-3"
                      >
                        Edit
                      </button>
                      <button
                        onClick={() => handleDeleteUser(user.id)}
                        className="text-red-600 hover:text-red-900"
                      >
                        <Trash2 className="w-5 h-5" />
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      {/* Create User Modal */}
      {createModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div
            className="absolute inset-0 bg-black/60"
            onClick={() => setCreateModalOpen(false)}
          />
          <div className="relative bg-white rounded-lg shadow-xl w-full max-w-lg">
            <form onSubmit={handleCreateUser}>
              <div className="px-6 pt-6 pb-4">
                <h3 className="text-lg leading-6 font-medium text-gray-900">
                  Create New User
                </h3>
                <div className="mt-4 space-y-4">
                  <div>
                    <label
                      htmlFor="name"
                      className="block text-sm font-medium text-gray-700"
                    >
                      Full Name
                    </label>
                    <input
                      type="text"
                      name="name"
                      required
                      className="mt-1 focus:ring-indigo-500 focus:border-indigo-500 block w-full shadow-sm sm:text-sm border-gray-300 rounded-md border p-2"
                      placeholder="John Doe"
                    />
                  </div>
                  <div>
                    <label
                      htmlFor="email"
                      className="block text-sm font-medium text-gray-700"
                    >
                      Email
                    </label>
                    <input
                      type="email"
                      name="email"
                      required
                      className="mt-1 focus:ring-indigo-500 focus:border-indigo-500 block w-full shadow-sm sm:text-sm border-gray-300 rounded-md border p-2"
                    />
                  </div>
                  <div>
                    <label
                      htmlFor="password"
                      className="block text-sm font-medium text-gray-700"
                    >
                      Password
                    </label>
                    <input
                      type="password"
                      name="password"
                      required
                      minLength={8}
                      className="mt-1 focus:ring-indigo-500 focus:border-indigo-500 block w-full shadow-sm sm:text-sm border-gray-300 rounded-md border p-2"
                    />
                  </div>
                  <div>
                    <label
                      htmlFor="role"
                      className="block text-sm font-medium text-gray-700"
                    >
                      Role
                    </label>
                    <select
                      name="role"
                      className="mt-1 block w-full pl-3 pr-10 py-2 text-base border-gray-300 focus:outline-none focus:ring-indigo-500 focus:border-indigo-500 sm:text-sm rounded-md border"
                    >
                      <option value="user">User</option>
                      <option value="admin">Admin</option>
                      <option value="auditor">Auditor</option>
                    </select>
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

      {editModalOpen && editEntry && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div
            className="absolute inset-0 bg-black/60"
            onClick={() => {
              setEditModalOpen(false);
              setEditEntry(null);
            }}
          />
          <div className="relative bg-white rounded-lg shadow-xl w-full max-w-lg">
            <form onSubmit={handleUpdateUser}>
              <div className="px-6 pt-6 pb-4">
                <h3 className="text-lg leading-6 font-medium text-gray-900">
                  Edit User
                </h3>
                {editEntry.quota && (
                  <div className="mt-3 rounded border border-gray-200 bg-gray-50 p-3 text-sm text-gray-700">
                    <div>
                      Stores: {editEntry.quota.used_stores || 0} /{" "}
                      {editEntry.quota.max_stores || "?"}
                    </div>
                    <div>
                      CPU: {editEntry.quota.cpu_used || "?"} /{" "}
                      {editEntry.quota.cpu_total || "?"}
                    </div>
                    <div>
                      Memory: {editEntry.quota.memory_used || "?"} /{" "}
                      {editEntry.quota.memory_total || "?"}
                    </div>
                  </div>
                )}
                <div className="mt-4 space-y-4">
                  <div>
                    <label
                      htmlFor="name"
                      className="block text-sm font-medium text-gray-700"
                    >
                      Full Name
                    </label>
                    <input
                      type="text"
                      name="name"
                      required
                      defaultValue={`${editEntry.user.first_name} ${editEntry.user.last_name}`}
                      className="mt-1 focus:ring-indigo-500 focus:border-indigo-500 block w-full shadow-sm sm:text-sm border-gray-300 rounded-md border p-2"
                    />
                  </div>
                  <div>
                    <label
                      htmlFor="email"
                      className="block text-sm font-medium text-gray-700"
                    >
                      Email
                    </label>
                    <input
                      type="email"
                      name="email"
                      required
                      defaultValue={editEntry.user.email}
                      className="mt-1 focus:ring-indigo-500 focus:border-indigo-500 block w-full shadow-sm sm:text-sm border-gray-300 rounded-md border p-2"
                    />
                  </div>
                  <div>
                    <label
                      htmlFor="password"
                      className="block text-sm font-medium text-gray-700"
                    >
                      Password
                    </label>
                    <input
                      type="password"
                      name="password"
                      required
                      minLength={8}
                      className="mt-1 focus:ring-indigo-500 focus:border-indigo-500 block w-full shadow-sm sm:text-sm border-gray-300 rounded-md border p-2"
                    />
                  </div>
                  <div>
                    <label
                      htmlFor="role"
                      className="block text-sm font-medium text-gray-700"
                    >
                      Role
                    </label>
                    <select
                      name="role"
                      defaultValue={editEntry.user.role}
                      className="mt-1 block w-full pl-3 pr-10 py-2 text-base border-gray-300 focus:outline-none focus:ring-indigo-500 focus:border-indigo-500 sm:text-sm rounded-md border"
                    >
                      <option value="user">User</option>
                      <option value="admin">Admin</option>
                      <option value="auditor">Auditor</option>
                    </select>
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
                      defaultValue={editEntry.user.plan || "basic"}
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
                  Save
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setEditModalOpen(false);
                    setEditEntry(null);
                  }}
                  className="inline-flex justify-center rounded-md border border-gray-300 shadow-sm px-4 py-2 bg-white text-sm font-medium text-gray-700 hover:bg-gray-50 focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-indigo-500"
                >
                  Cancel
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
