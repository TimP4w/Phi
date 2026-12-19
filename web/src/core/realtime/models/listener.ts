import { Message } from "./message";

export type Listener = {
  id: string;
  handle: (data: Message) => void;
};
