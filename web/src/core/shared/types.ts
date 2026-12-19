const TYPES = {
  WebSocket: Symbol.for("WebSocket"),
  Http: Symbol.for("Http"),
  Notifier: Symbol.for("Notifier"),
  TreeService: Symbol.for("TreeService"),
  ResourceService: Symbol.for("ResourceService"),
  TrivyService: Symbol.for("TrivyService"),
  // Use cases
  ReconcileUseCase: Symbol.for("ReconcileUseCase"),
  SuspendUseCase: Symbol.for("SuspendUseCase"),
  ResumeUseCase: Symbol.for("ResumeUseCase"),
  WatchLogsUseCase: Symbol.for("WatchLogsUseCase"),
  StopWatchLogsUseCase: Symbol.for("StopWatchLogsUseCase"),
  DescribeNodeUseCase: Symbol.for("DescribeNodeUseCase"),
  FetchEventsUseCase: Symbol.for("FetchEventsUseCase"),
  LayoutTreeUseCase: Symbol.for("LayoutTreeUseCase"),
  NetworkTopologyUseCase: Symbol.for("NetworkTopologyUseCase"),
  HandleWsMessageUseCase: Symbol.for("HandleWsMessageUseCase"),
  WatchMetricsUseCase: Symbol.for("WatchMetricsUseCase"),
  StopWatchMetricsUseCase: Symbol.for("StopWatchMetricsUseCase"),
  GetTrivyFindingsUseCase: Symbol.for("GetTrivyFindingsUseCase"),
};

export { TYPES };
