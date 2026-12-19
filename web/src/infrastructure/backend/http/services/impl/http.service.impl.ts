import { injectable } from "inversify";
import { HttpService } from "../../../../../core/http/services/http.service";
import { env } from "../../../../../core/shared/env";
import logger from "../../../../../core/shared/logger";

function hasJsonBody(response: Response): boolean {
  if (response.status === 204 || response.headers.get("Content-Length") === "0") return false;
  return response.headers.get("Content-Type")?.includes("application/json") ?? false;
}

@injectable()
class HttpServiceImpl implements HttpService {
  get<T>(path: string): Promise<T> {
    return this.request(path, undefined, (response) => response.json());
  }

  getYAML(path: string): Promise<string> {
    return this.request(path, undefined, (response, url) => {
      const contentType = response.headers.get("Content-Type");
      if (!contentType?.includes("application/x-yaml")) {
        throw new Error(`Expected YAML response from ${url}, but got ${contentType}`);
      }
      return response.text();
    });
  }

  patch<I, T>(path: string, data: I): Promise<T> {
    const init: RequestInit = {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(data),
    };
    return this.request(path, init, (response) =>
      hasJsonBody(response) ? response.json() : (undefined as T),
    );
  }

  private async request<T>(
    path: string,
    init: RequestInit | undefined,
    parse: (response: Response, url: string) => Promise<T> | T,
  ): Promise<T> {
    const url = `${env.API_URL}${path}`;
    try {
      const response = await fetch(url, init);
      if (!response.ok) {
        throw new Error(`HTTP ${response.status} ${response.statusText} for ${url}`);
      }
      return await parse(response, url);
    } catch (error) {
      logger.error(`${init?.method ?? "GET"} ${url} failed`, error);
      throw error;
    }
  }
}

export { HttpServiceImpl };
