export interface HttpService {
  get<T>(path: string): Promise<T>;
  getYAML(path: string): Promise<string>;
  patch<I, T>(path: string, data: I): Promise<T>;
}
