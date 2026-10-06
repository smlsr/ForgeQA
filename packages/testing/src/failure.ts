/** An error a handler turns into the contract error body `{code, message}`. */
export class ApiFailure extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiFailure";
    this.status = status;
    this.code = code;
  }
}

export const notFound = (message: string): ApiFailure => new ApiFailure(404, "not_found", message);
export const badRequest = (message: string): ApiFailure => new ApiFailure(400, "bad_request", message);
export const forbidden = (message: string): ApiFailure => new ApiFailure(403, "forbidden", message);
export const unauthorized = (message: string): ApiFailure => new ApiFailure(401, "unauthorized", message);
