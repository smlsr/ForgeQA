import { createRoot } from "react-dom/client";

function Counter({ items }: { items: string[] }) {
  const doubled = items.map((item) => item + item);
  return <ul>{doubled.map((item) => <li key={item}>{item}</li>)}</ul>;
}

createRoot(document.getElementById("root")!).render(<Counter items={["a", "b"]} />);
