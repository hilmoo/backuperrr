import * as z from "zod";
import { AuthLoginBody } from "#/api/schemas/auth/auth";

export const loginSchema = AuthLoginBody.extend({
  password: z.string().min(1, "Password is required"),
});
export type loginSchemaTypes = z.input<typeof loginSchema>;
