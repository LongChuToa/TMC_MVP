import type {
  AuditPage,
  ChangeEmployeeStatusRequest,
  ChangeEmployeeStatusResponse,
  Employee,
  EmployeeCreateRequest,
  EmployeePage,
  EmployeeQuery,
  EmployeeUpdateRequest,
  GrantRoleRequest,
  LoginRequest,
  Principal,
  RoleGrant,
  TokenResponse,
} from "../domain/model"

/**
 * The only door the screens use. HTTP and the sample data are two adapters
 * behind this port, chosen once in the composition root.
 */
export interface AdminApi {
  readonly capabilities: {
    mode: "mock" | "http"
    /** The public API can grant and revoke a role, and has no operation that lists grants. */
    listsRoleGrants: boolean
    canSimulateConflict: boolean
  }

  login(body: LoginRequest): Promise<TokenResponse>
  refresh(): Promise<TokenResponse>
  logout(accessToken: string | null): Promise<void>
  currentPrincipal(accessToken: string): Principal | null
  subscribeSession?(listener: (session: TokenResponse | null) => void): () => void

  listEmployees(query: EmployeeQuery, accessToken: string): Promise<EmployeePage>
  getEmployee(id: string, accessToken: string): Promise<{ employee: Employee; etag: string }>
  createEmployee(
    body: EmployeeCreateRequest,
    idempotencyKey: string,
    accessToken: string,
  ): Promise<Employee>
  updateEmployee(
    id: string,
    body: EmployeeUpdateRequest,
    ifMatch: string,
    accessToken: string,
  ): Promise<{ employee: Employee; etag: string }>
  changeStatus(
    id: string,
    body: ChangeEmployeeStatusRequest,
    ifMatch: string,
    idempotencyKey: string,
    accessToken: string,
  ): Promise<ChangeEmployeeStatusResponse>
  listAudit(
    id: string,
    query: { cursor?: string; limit?: number },
    accessToken: string,
  ): Promise<AuditPage>

  listRoleGrants(accountId: string, accessToken: string): Promise<RoleGrant[]>
  grantRole(
    accountId: string,
    body: GrantRoleRequest,
    idempotencyKey: string,
    accessToken: string,
  ): Promise<RoleGrant>
  revokeRole(accountId: string, grantId: string, accessToken: string): Promise<void>
  unlockAccount(accountId: string, idempotencyKey: string, accessToken: string): Promise<void>
  simulateExternalUpdate(id: string, accessToken: string): Promise<void>
}
