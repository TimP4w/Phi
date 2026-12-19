import { describe, it, expect, vi } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import ResourceDetailPanel from "./ResourceDetailPanel";
import { renderWithProviders, makeTestContainer } from "../../../test/render";
import { FluxTreeStore } from "../../../core/fluxTree/stores/fluxTree.store";
import { MetricsStore } from "../../../core/metrics/stores/metrics.store";
import { TYPES } from "../../../core/shared/types";
import { makeDto } from "../../../test/fixtures";
import { Pod, Kustomization } from "../../../core/fluxTree/models/tree";

const podNode = () =>
  new Pod(makeDto({
    uid: "pod1", kind: "Pod", name: "web", namespace: "ns", status: "failed", hasMetrics: true,
    conditions: [{ type: "Ready", status: "False", message: "container crashed", reason: "CrashLoop", lastTransitionTime: "2026-01-01T00:00:00Z" }],
    podMetadata: { phase: "Running", image: "", containers: [
      { name: "main", image: "img:1", ready: false, started: true, restartCount: 3, state: "Waiting", reason: "CrashLoopBackOff" },
    ] } as never,
  }));

describe("ResourceDetailPanel", () => {
  it("prompts to select a resource when none is given", () => {
    renderWithProviders(<ResourceDetailPanel />);
    expect(screen.getByText("Select a resource to see its details.")).toBeInTheDocument();
  });

  it("renders a mobile close button and fires onClose", async () => {
    const onClose = vi.fn();
    renderWithProviders(<ResourceDetailPanel onClose={onClose} />);
    await userEvent.click(screen.getByLabelText("Close details"));
    expect(onClose).toHaveBeenCalled();
  });

  it("shows the failing-condition alert for a failed Pod", () => {
    renderWithProviders(<ResourceDetailPanel node={podNode()} />);
    expect(screen.getByText("container crashed")).toBeInTheDocument();
  });

  it("exposes a Logs tab for a Pod and switches to it", async () => {
    const c = makeTestContainer();
    renderWithProviders(<ResourceDetailPanel node={podNode()} />, { container: c });
    await userEvent.click(screen.getByRole("tab", { name: "Logs" }));
    // The Logs tab renders (the pod isn't in the store cache, so it prompts).
    await waitFor(() => expect(screen.getByText("No pod selected")).toBeInTheDocument());
  });

  it("switches to the Describe tab and shows the empty definition", async () => {
    const c = makeTestContainer();
    c.rebind(TYPES.DescribeNodeUseCase).toConstantValue({ execute: vi.fn().mockResolvedValue("") });
    renderWithProviders(<ResourceDetailPanel node={podNode()} />, { container: c });
    await userEvent.click(screen.getByRole("tab", { name: "Describe" }));
    await waitFor(() => expect(screen.getByText("No resource definition")).toBeInTheDocument());
  });

  it("shows a revision-drift alert for a drifted Kustomization", () => {
    const ks = new Kustomization(makeDto({
      uid: "ks", kind: "Kustomization", name: "app", namespace: "flux-system",
      kustomizationMetadata: { path: "./", sourceRef: { kind: "GitRepository", name: "r" }, lastAppliedRevision: "main@sha1:aaaaaaa", lastAttemptedRevision: "main@sha1:bbbbbbb", dependsOn: [] },
    }));
    renderWithProviders(<ResourceDetailPanel node={ks} />);
    expect(screen.getByText("Revision drift")).toBeInTheDocument();
  });

  it("offers a Metrics tab when the resource has metrics and Prometheus is active", async () => {
    const c = makeTestContainer();
    c.get(MetricsStore).applyStatus({ name: "p", status: "active" });
    renderWithProviders(<ResourceDetailPanel node={podNode()} />, { container: c });
    expect(screen.getByRole("tab", { name: "Metrics" })).toBeInTheDocument();
  });

  it("loads the YAML each time the Describe tab is opened", async () => {
    const describe = vi.fn().mockResolvedValue("");
    const c = makeTestContainer();
    c.rebind(TYPES.DescribeNodeUseCase).toConstantValue({ execute: describe });
    renderWithProviders(<ResourceDetailPanel node={podNode()} />, { container: c });
    expect(describe).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("tab", { name: "Describe" }));
    await waitFor(() => expect(describe).toHaveBeenCalledWith("pod1"));
    await userEvent.click(screen.getByRole("tab", { name: "Main" }));
    await userEvent.click(screen.getByRole("tab", { name: "Describe" }));
    await waitFor(() => expect(describe).toHaveBeenCalledTimes(2));
  });

  it("keeps the log stream running when the pod is patched, and stops it on leave", () => {
    const watch = vi.fn().mockResolvedValue(undefined);
    const stop = vi.fn();
    const c = makeTestContainer();
    c.rebind(TYPES.WatchLogsUseCase).toConstantValue({ execute: watch });
    c.rebind(TYPES.StopWatchLogsUseCase).toConstantValue({ execute: stop });
    const store = c.get(FluxTreeStore);
    const patch = (status: "pending" | "failed") => {
      store.upsertResource(makeDto({ uid: "pod1", kind: "Pod", group: "", name: "web", status }));
      return store.findResourceByUid("pod1");
    };

    const { rerender, unmount } = renderWithProviders(<ResourceDetailPanel node={patch("pending")} />, { container: c });
    rerender(<ResourceDetailPanel node={patch("failed")} />);
    expect(watch).toHaveBeenCalledTimes(1);
    expect(stop).not.toHaveBeenCalled();

    unmount();
    expect(stop).toHaveBeenCalledTimes(1);
  });

  it("links a HelmRelease to its HelmRepository", () => {
    const c = makeTestContainer();
    const store = c.get(FluxTreeStore);
    store.syncResources([
      makeDto({ uid: "charts", kind: "HelmRepository", group: "source.toolkit.fluxcd.io", name: "charts", namespace: "apps", fluxRole: "repository" }),
      makeDto({ uid: "hr", kind: "HelmRelease", group: "helm.toolkit.fluxcd.io", name: "app", namespace: "apps",
        helmReleaseMetadata: { chartName: "app", chartVersion: "1", sourceRef: { kind: "HelmRepository", name: "charts" } } }),
    ]);
    renderWithProviders(<ResourceDetailPanel node={store.findResourceByUid("hr")} />, { container: c });
    const link = screen.getAllByText("charts (HelmRepository)").map((el) => el.closest("a")).find(Boolean);
    expect(link).toHaveAttribute("href", expect.stringMatching(/\/charts$/));
  });

  it("shows a dependency in another namespace", () => {
    const c = makeTestContainer();
    const store = c.get(FluxTreeStore);
    const ks = { kind: "Kustomization", group: "kustomize.toolkit.fluxcd.io", fluxRole: "application" } as const;
    store.syncResources([
      makeDto({ ...ks, uid: "infra", name: "infra", namespace: "flux-system" }),
      makeDto({ ...ks, uid: "app", name: "app", namespace: "apps",
        kustomizationMetadata: { path: "./", sourceRef: { kind: "GitRepository", name: "r" }, lastAppliedRevision: "", lastAttemptedRevision: "", dependsOn: [{ name: "infra", namespace: "flux-system" }] } }),
    ]);
    renderWithProviders(<ResourceDetailPanel node={store.findResourceByUid("app")} />, { container: c });
    expect(screen.getByText("infra")).toBeInTheDocument();
  });
});
