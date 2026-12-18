import { useState } from "react";
import { Button, Container, Stepper, Title } from "@mantine/core";
import { useNavigate } from "@tanstack/react-router";
import type { AgentModelCreateResponse } from "proto/modelsV1";
import { CreateAgentForm } from "../components/create-agent-form";
import { EnrollmentProgress } from "../components/enrollment-progress";
import { StartAgentStep } from "../components/start-agent-step";

export function AgentNewPage() {
  const navigate = useNavigate();
  const [created, setCreated] = useState<AgentModelCreateResponse>();
  const [step, setStep] = useState(0);
  const agent = created?.agent;

  return (
    <Container size="md" py="xl">
      <Title order={2} mb="lg">
        New agent
      </Title>
      <Stepper active={step} allowNextStepsSelect={false}>
        <Stepper.Step label="Name and schedule">
          <CreateAgentForm
            onCreated={(res) => {
              setCreated(res);
              setStep(1);
            }}
          />
        </Stepper.Step>
        <Stepper.Step label="Start the agent">
          {agent && created && (
            <StartAgentStep name={agent.name} token={created.token} onDone={() => setStep(2)} />
          )}
        </Stepper.Step>
        <Stepper.Step label="Enroll and provision">
          {agent && (
            <>
              <EnrollmentProgress agentId={agent.id} />
              <Button
                mt="lg"
                variant="default"
                onClick={() => navigate({ to: "/agents/$agentId", params: { agentId: agent.id } })}
              >
                Open agent
              </Button>
            </>
          )}
        </Stepper.Step>
      </Stepper>
    </Container>
  );
}
