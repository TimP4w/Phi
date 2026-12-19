import { describe, it, expect, vi } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import ReconcileSuspendButtonGroup from "./ReconcileSuspendButtonGroup";
import { renderWithProviders, makeTestContainer } from "../../../test/render";
import { TYPES } from "../../../core/shared/types";
import { kustomization } from "../../../test/fixtures";
import { FluxResource } from "../../../core/fluxTree/models/tree";

const containerWith = (recon = vi.fn().mockResolvedValue(undefined), susp = vi.fn().mockResolvedValue(undefined), res = vi.fn().mockResolvedValue(undefined)) => {
  const c = makeTestContainer();
  c.rebind(TYPES.ReconcileUseCase).toConstantValue({ execute: recon });
  c.rebind(TYPES.SuspendUseCase).toConstantValue({ execute: susp });
  c.rebind(TYPES.ResumeUseCase).toConstantValue({ execute: res });
  return { c, recon, susp, res };
};

describe("ReconcileSuspendButtonGroup", () => {
  it("triggers reconcile on the reconcile button", async () => {
    const { c, recon } = containerWith();
    const ks = kustomization({ fluxMetadata: { isReconciling: false, isSuspended: false } }) as unknown as FluxResource;
    renderWithProviders(<ReconcileSuspendButtonGroup resource={ks} />, { container: c });
    await userEvent.click(screen.getByRole("button", { name: "Reconcile" }));
    expect(recon).toHaveBeenCalledWith(ks.uid);
  });

  it("suspends an active resource, then reflects the suspended state", async () => {
    const { c, susp } = containerWith();
    const ks = kustomization({ fluxMetadata: { isReconciling: false, isSuspended: false } }) as unknown as FluxResource;
    const { rerender } = renderWithProviders(<ReconcileSuspendButtonGroup resource={ks} />, { container: c });
    await userEvent.click(screen.getByRole("button", { name: "Suspend" }));
    expect(susp).toHaveBeenCalledWith(ks.uid);
    const suspended = kustomization({ fluxMetadata: { isReconciling: false, isSuspended: true } }) as unknown as FluxResource;
    rerender(<ReconcileSuspendButtonGroup resource={suspended} />);
    await waitFor(() => expect(screen.getByRole("button", { name: "Resume" })).toBeInTheDocument());
  });

  it("resumes a suspended resource", async () => {
    const { c, res } = containerWith();
    const ks = kustomization({ fluxMetadata: { isReconciling: false, isSuspended: true } }) as unknown as FluxResource;
    renderWithProviders(<ReconcileSuspendButtonGroup resource={ks} />, { container: c });
    await userEvent.click(screen.getByRole("button", { name: "Resume" }));
    expect(res).toHaveBeenCalledWith(ks.uid);
  });

  it("recovers when the action fails", async () => {
    const { c, susp } = containerWith(undefined, vi.fn().mockRejectedValue(new Error("nope")));
    const ks = kustomization({ fluxMetadata: { isReconciling: false, isSuspended: false } }) as unknown as FluxResource;
    renderWithProviders(<ReconcileSuspendButtonGroup resource={ks} />, { container: c });
    await userEvent.click(screen.getByRole("button", { name: "Suspend" }));
    await userEvent.click(screen.getByRole("button", { name: "Suspend" }));
    expect(susp).toHaveBeenCalledTimes(2);
  });
});
