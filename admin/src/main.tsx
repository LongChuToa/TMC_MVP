import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom"
import { SessionProvider } from "./app/session"
import "./styles.css"
import { EmployeeDetailPage } from "./ui/EmployeeDetailPage"
import { EmployeeFormPage } from "./ui/EmployeeFormPage"
import { EmployeeListPage } from "./ui/EmployeeListPage"
import { LoginPage } from "./ui/LoginPage"
import { RequireAuth, Shell } from "./ui/Shell"

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <SessionProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route element={<RequireAuth />}>
            <Route element={<Shell />}>
              <Route index element={<Navigate to="/employees" replace />} />
              <Route path="/employees" element={<EmployeeListPage />} />
              <Route path="/employees/new" element={<EmployeeFormPage mode="create" />} />
              <Route path="/employees/:id" element={<EmployeeDetailPage />} />
              <Route path="/employees/:id/edit" element={<EmployeeFormPage mode="edit" />} />
            </Route>
          </Route>
          <Route path="*" element={<Navigate to="/employees" replace />} />
        </Routes>
      </BrowserRouter>
    </SessionProvider>
  </StrictMode>,
)
