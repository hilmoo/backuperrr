import { useNavigate } from "@tanstack/react-router";
import { AuthLayout } from "../components/auth-layout";
import { LoginForm } from "../components/login-form";

export function LoginPage() {
  const navigate = useNavigate();
  return (
    <AuthLayout title="backuperrr" subtitle="Sign in with the admin password">
      <LoginForm onSuccess={() => navigate({ to: "/" })} />
    </AuthLayout>
  );
}
