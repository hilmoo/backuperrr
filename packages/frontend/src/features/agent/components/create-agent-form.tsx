import { Alert, Button, NumberInput, Stack, Text, TextInput } from "@mantine/core";
import { zodResolver } from "@hookform/resolvers/zod";
import { Controller, useForm, useWatch } from "react-hook-form";
import type { AgentModelCreateResponse } from "proto/modelsV1";
import { getErrorMessage } from "#/shared/lib/errors";
import { describeCron } from "#/shared/lib/format";
import { useAgentCreate } from "../api/use-agent-create";
import { agentCreateSchema, type agentCreateSchemaTypes } from "../schemas";

const SECONDS_PER_HOUR = 3600;

export function CreateAgentForm({
  onCreated,
}: {
  onCreated: (res: AgentModelCreateResponse) => void;
}) {
  const mutation = useAgentCreate();
  const {
    register,
    control,
    handleSubmit,
    formState: { errors },
  } = useForm<agentCreateSchemaTypes>({
    resolver: zodResolver(agentCreateSchema),
    defaultValues: { name: "", schedule: "15 * * * *", maxAgeHours: 3 },
  });
  const schedule = useWatch({ control, name: "schedule" });

  const onSubmit = handleSubmit((values) =>
    mutation.mutate(
      {
        name: values.name.trim(),
        schedule: values.schedule.trim(),
        maxAgeSeconds: Math.round(Number(values.maxAgeHours) * SECONDS_PER_HOUR),
      },
      { onSuccess: (res) => res.data && onCreated(res.data) },
    ),
  );

  return (
    <form onSubmit={onSubmit} noValidate>
      <Stack>
        {mutation.isError && (
          <Alert color="red" variant="light">
            {getErrorMessage(mutation.error)}
          </Alert>
        )}
        <TextInput
          label="Name"
          description="Also the repo folder and the gateway login, e.g. vaultwarden"
          error={errors.name?.message}
          {...register("name")}
        />
        <TextInput
          label="Schedule"
          description={describeCron(schedule) ?? "cron: minute hour day month weekday"}
          error={errors.schedule?.message}
          {...register("schedule")}
        />
        <Controller
          control={control}
          name="maxAgeHours"
          render={({ field }) => (
            <NumberInput
              label="Max age (hours)"
              description="Alert when the newest successful backup is older than this"
              min={0.25}
              step={0.5}
              error={errors.maxAgeHours?.message}
              value={field.value}
              onChange={(v) => field.onChange(typeof v === "number" ? v : Number(v))}
            />
          )}
        />
        <Text size="xs" c="dimmed">
          What the agent backs up is set in its own agent.yaml on the host, never here.
        </Text>
        <Button type="submit" loading={mutation.isPending} w="fit-content">
          Create agent
        </Button>
      </Stack>
    </form>
  );
}
