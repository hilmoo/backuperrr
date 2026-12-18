import { z } from "zod";
import { AgentCreateBody, AgentPolicyUpdateBody } from "#/api/schemas/agent/agent";
import { describeCron } from "#/shared/lib/format";

const schedule = z
  .string()
  .trim()
  .refine((v) => describeCron(v) !== undefined, "Enter a 5-field cron expression, e.g. 15 * * * *");

const optionalCount = z.number().int().min(0, "Must be 0 or more").optional();

export const agentCreateSchema = AgentCreateBody.omit({ maxAgeSeconds: true }).extend({
  name: z
    .string()
    .trim()
    .regex(
      /^[a-z0-9][a-z0-9-]{1,62}$/,
      "2-63 lowercase letters, digits and dashes; it becomes the repo folder and gateway login",
    ),
  schedule,
  maxAgeHours: z.number().positive("Must be more than 0"),
});
export type agentCreateSchemaTypes = z.input<typeof agentCreateSchema>;

export const agentPolicyUpdateSchema = AgentPolicyUpdateBody.omit({
  agentId: true,
  maxAgeSeconds: true,
  keepWithinSeconds: true,
}).extend({
  schedule,
  maxAgeHours: z.number().positive("Must be more than 0"),
  keepWithinDays: optionalCount,
  keepDaily: optionalCount,
  keepWeekly: optionalCount,
  keepMonthly: optionalCount,
});
export type agentPolicyUpdateSchemaTypes = z.input<typeof agentPolicyUpdateSchema>;
