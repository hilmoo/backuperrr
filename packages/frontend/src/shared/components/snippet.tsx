import { Button, Code, CopyButton, Stack } from "@mantine/core";

export function Snippet({ code }: { code: string }) {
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
