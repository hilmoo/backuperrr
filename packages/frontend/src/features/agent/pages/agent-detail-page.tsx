import { useState } from "react";
import { Alert, Container, Loader, Stack, Tabs } from "@mantine/core";
import { useNavigate } from "@tanstack/react-router";
import { DbSchemaRunKind } from "proto/modelsV1";
import { RunTable } from "#/features/run";
import { SnapshotTable } from "#/features/snapshot";
import { getErrorMessage } from "#/shared/lib/errors";
import { useAgentGet } from "../api/use-agent-get";
import { AgentHeader } from "../components/agent-header";
import { ConfigPanel } from "../components/config-panel";
import { OverviewPanel } from "../components/overview-panel";
import { PolicyForm } from "../components/policy-form";
import { RestoreDialog } from "../components/restore-dialog";
import { SettingsPanel } from "../components/settings-panel";

const TABS = ["overview", "runs", "snapshots", "restores", "config", "policy", "settings"];

export function AgentDetailPage({
  agentId,
  tab,
  onTabChange,
  runId,
  onRunChange,
}: {
  agentId: string;
  tab?: string;
  onTabChange: (tab: string) => void;
  runId?: string;
  onRunChange: (runId?: string) => void;
}) {
  const navigate = useNavigate();
  const { data: agent, isPending, error } = useAgentGet(agentId);
  const [restore, setRestore] = useState<{ opened: boolean; snapshot?: string }>({ opened: false });

  if (isPending) {
    return (
      <Container py="xl">
        <Loader />
      </Container>
    );
  }
  if (error || !agent) {
    return (
      <Container py="xl">
        <Alert color="red">{getErrorMessage(error)}</Alert>
      </Container>
    );
  }
  return (
    <Container size="xl" py="xl">
      <Stack>
        <AgentHeader agent={agent} onRestore={() => setRestore({ opened: true })} />
        <Tabs
          value={tab && TABS.includes(tab) ? tab : "overview"}
          onChange={(value) => value && onTabChange(value)}
          keepMounted={false}
        >
          <Tabs.List>
            <Tabs.Tab value="overview">Overview</Tabs.Tab>
            <Tabs.Tab value="runs">Runs</Tabs.Tab>
            <Tabs.Tab value="snapshots">Snapshots</Tabs.Tab>
            <Tabs.Tab value="restores">Restores</Tabs.Tab>
            <Tabs.Tab value="config">Configuration</Tabs.Tab>
            <Tabs.Tab value="policy">Policy</Tabs.Tab>
            <Tabs.Tab value="settings">Settings</Tabs.Tab>
          </Tabs.List>
          <Tabs.Panel value="overview" pt="md">
            <OverviewPanel agent={agent} />
          </Tabs.Panel>
          <Tabs.Panel value="runs" pt="md">
            <RunTable agentId={agent.id} selectedId={runId} onSelect={onRunChange} />
          </Tabs.Panel>
          <Tabs.Panel value="snapshots" pt="md">
            <SnapshotTable
              agentId={agent.id}
              onRestore={(snapshot) => setRestore({ opened: true, snapshot })}
            />
          </Tabs.Panel>
          <Tabs.Panel value="restores" pt="md">
            <RunTable
              agentId={agent.id}
              kind={DbSchemaRunKind.RESTORE}
              selectedId={runId}
              onSelect={onRunChange}
            />
          </Tabs.Panel>
          <Tabs.Panel value="config" pt="md">
            <ConfigPanel agent={agent} />
          </Tabs.Panel>
          <Tabs.Panel value="policy" pt="md">
            <PolicyForm key={agent.policy?.version} agent={agent} />
          </Tabs.Panel>
          <Tabs.Panel value="settings" pt="md">
            <SettingsPanel agent={agent} onDeleted={() => navigate({ to: "/" })} />
          </Tabs.Panel>
        </Tabs>
      </Stack>
      <RestoreDialog
        agentId={agent.id}
        opened={restore.opened}
        initialSnapshot={restore.snapshot}
        onClose={() => setRestore({ opened: false })}
      />
    </Container>
  );
}
