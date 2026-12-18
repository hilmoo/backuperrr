import { useState } from "react";
import { Alert, Button, Checkbox, Code, CopyButton, Group, Stack, Tabs, Text } from "@mantine/core";
import { useSystemStatus } from "#/features/system";

function Snippet({ code }: { code: string }) {
  return (
    <Stack gap={4}>
      <Code block>{code}</Code>
      <CopyButton value={code}>
        {({ copied, copy }) => (
          <Button size="xs" variant="light" w="fit-content" onClick={copy}>
            {copied ? "Copied" : "Copy"}
          </Button>
        )}
      </CopyButton>
    </Stack>
  );
}

export function agentYamlExample(): string {
  return `schedule: "15 * * * *"        # used until the controller sends a policy
restore_dir: /restore          # UI restores land here; must not overlap any source
sources:
  - name: data
    driver: files
    files:
      paths: [/data]
      excludes: ["*.tmp"]
hooks:
  pre_backup: []
  post_backup: []
`;
}

/** Shows the new agent's token once, with ready-to-copy ways to start the agent. */
export function StartAgentStep({
  name,
  token,
  onDone,
}: {
  name: string;
  token: string;
  onDone: () => void;
}) {
  const [saved, setSaved] = useState(false);
  const { data: system } = useSystemStatus();
  const controllerURL = `${system?.publicUrl ?? window.location.origin}/api`;
  const env = `AGENT_CONTROLLER_URL=${controllerURL}\nAGENT_TOKEN=${token}`;
  const docker = `docker run -d --name backup-agent-${name} --restart unless-stopped \\
  -e AGENT_CONTROLLER_URL=${controllerURL} \\
  -e AGENT_TOKEN=${token} \\
  -v backup-agent-${name}-state:/state \\
  -v backup-agent-${name}-staging:/staging \\
  -v /srv/restore/${name}:/restore \\
  -v ./agent.yaml:/etc/backup-agent/agent.yaml:ro \\
  -v /path/to/data:/data:ro \\
  backuperrr-agent:latest run`;

  return (
    <Stack>
      <Alert color="yellow" variant="light" title="Save the token now">
        Only its hash is stored, so it cannot be shown again. Rotate it in the agent settings if it
        is lost.
      </Alert>
      <Snippet code={token} />
      <Tabs defaultValue="env">
        <Tabs.List>
          <Tabs.Tab value="env">Environment</Tabs.Tab>
          <Tabs.Tab value="docker">docker run</Tabs.Tab>
          <Tabs.Tab value="config">agent.yaml</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="env" pt="sm">
          <Snippet code={env} />
        </Tabs.Panel>
        <Tabs.Panel value="docker" pt="sm">
          <Text size="sm" c="dimmed" mb="xs">
            /state must be private and persistent: it holds the agent&apos;s key and credentials.
          </Text>
          <Snippet code={docker} />
        </Tabs.Panel>
        <Tabs.Panel value="config" pt="sm">
          <Text size="sm" c="dimmed" mb="xs">
            A starter config to edit on the host. Sources and hooks stay there; the controller only
            shows them.
          </Text>
          <Snippet code={agentYamlExample()} />
        </Tabs.Panel>
      </Tabs>
      <Group>
        <Checkbox
          label="I've saved the token"
          checked={saved}
          onChange={(e) => setSaved(e.currentTarget.checked)}
        />
        <Button disabled={!saved} onClick={onDone}>
          Next: wait for the agent
        </Button>
      </Group>
    </Stack>
  );
}
