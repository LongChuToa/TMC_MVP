import { HttpAdminApi } from "../adapters/http/httpAdminApi"
import { MockAdminApi } from "../adapters/mock/mockAdminApi"
import type { AdminApi } from "../ports/adminApi"

/** The only place that chooses an adapter. Screens depend on AdminApi, not on this file. */
export function createAdminApi(): AdminApi {
  if (import.meta.env.VITE_API_MODE === "http") {
    return new HttpAdminApi(import.meta.env.VITE_API_BASE_URL ?? "")
  }
  return new MockAdminApi()
}
