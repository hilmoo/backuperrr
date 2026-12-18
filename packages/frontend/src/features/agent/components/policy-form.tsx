import { Alert, Button, Group, NumberInput, Stack, Switch, Text, TextInput } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { zodResolver } from "@hookform/resolvers/zod";
import { Controller, useForm, useWatch, type Control } from "react-hook-form";
import type { AgentModelBase } from "proto/modelsV1";
import { getErrorMessage } from "#/shared/lib/errors";
import { describeCron } from "#/shared/lib/format";
import { useAgentPolicyUpdate } from "../api/use-agent-policy-update";
import { agentPolicyUpdateSchema, type agentPolicyUpdateSchemaTypes } from "../schemas";

const SECONDS_PER_HOUR = 3600;
const SECONDS_PER_DAY = 86_400;

type NumberField = "maxAgeHours" | "keepWithinDays" | "keepDaily" | "keepWeekly" | "keepMonthly";

function NumberField({
  control,
  name,
  label,
  error,
}: {
  control: Control<agentPolicyUpdateSchemaTypes>;
  name: NumberField;
  label: string;
  error?: string;
}) {
  return (
    <Controller
      control={control}
      name={name}
      render={({ field }) => (
        <NumberInput
          label={label}
          min={0}
          error={error}
          value={field.value ?? ""}
          onChange={(v) => field.onChange(v === "" ? undefined : Number(v))}
        />
      )}
    />
  );
}

export function PolicyForm({ agent }: { agent: AgentModelBase }) {
  const p = agent.policy;
  const mutation = useAgentPolicyUpdate();
  const {
    register,
    control,
    handleSubmit,
    formState: { errors },
  } = useForm<agentPolicyUpdateSchemaTypes>({
    resolver: zodResolver(agentPolicyUpdateSchema),
    defaultValues: {
      schedule: p?.schedule ?? "",
      maxAgeHours: (p?.maxAgeSeconds ?? SECONDS_PER_HOUR) / SECONDS_PER_HOUR,
      enabled: p?.enabled ?? true,
      keepWithinDays:
        p?.keepWithinSeconds === undefined ? undefined : p.keepWithinSeconds / SECONDS_PER_DAY,
      keepDaily: p?.keepDaily,
      keepWeekly: p?.keepWeekly,
      keepMonthly: p?.keepMonthly,
    },
  });
  const schedule = useWatch({ control, name: "schedule" });

  const onSubmit = handleSubmit((v) =>
    mutation.mutate(
      {
        agentId: agent.id,
        schedule: v.schedule.trim(),
        maxAgeSeconds: Math.round(Number(v.maxAgeHours) * SECONDS_PER_HOUR),
        enabled: v.enabled,
        keepWithinSeconds:
          v.keepWithinDays === undefined
            ? undefined
            : Math.round(v.keepWithinDays * SECONDS_PER_DAY),
        keepDaily: v.keepDaily,
        keepWeekly: v.keepWeekly,
        keepMonthly: v.keepMonthly,
      },
      {
        onSuccess: () =>
          notifications.show({
            message: "Policy saved; the agent picks it up on its next sync",
            color: "green",
          }),
      },
    ),
  );

  return (
    <form onSubmit={onSubmit} noValidate>
      <Stack maw={560}>
        {mutation.isError && (
          <Alert color="red" variant="light">
            {getErrorMessage(mutation.error)}
          </Alert>
        )}
        <Text size="sm" c="dimmed">
          Policy version {p?.version ?? "—"}
        </Text>
        <TextInput
          label="Schedule"
          description={describeCron(schedule) ?? "cron: minute hour day month weekday"}
          error={errors.schedule?.message}
          {...register("schedule")}
        />
        <NumberField
          control={control}
          name="maxAgeHours"
          label="Max age (hours)"
          error={errors.maxAgeHours?.message}
        />
        <Controller
          control={control}
          name="enabled"
          render={({ field }) => (
            <Switch
              label="Scheduled backups enabled"
              checked={field.value}
              onChange={(e) => field.onChange(e.currentTarget.checked)}
            />
          )}
        />
        <Text fw={600} mt="sm">
          Retention requests
        </Text>
        <Text size="sm" c="dimmed">
          The worker keeps at least its own minimum; you can only ask for more. Leave empty for the
          minimum.
        </Text>
        <Group grow>
          <NumberField
            control={control}
            name="keepWithinDays"
            label="Keep all (days)"
            error={errors.keepWithinDays?.message}
          />
          <NumberField
            control={control}
            name="keepDaily"
            label="Daily"
            error={errors.keepDaily?.message}
          />
        </Group>
        <Group grow>
          <NumberField
            control={control}
            name="keepWeekly"
            label="Weekly"
            error={errors.keepWeekly?.message}
          />
          <NumberField
            control={control}
            name="keepMonthly"
            label="Monthly"
            error={errors.keepMonthly?.message}
          />
        </Group>
        <Button type="submit" loading={mutation.isPending} w="fit-content">
          Save policy
        </Button>
      </Stack>
    </form>
  );
}
