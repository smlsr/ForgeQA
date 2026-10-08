import { Panel } from "../components/Panel.jsx";

export function Settings({ bug }) {
  return (
    <Panel title="Settings">
      <label htmlFor="retries">Retry count</label>
      <input id="retries" type="number" defaultValue={30} />
      {bug ? <img src="/logo.svg" width="24" height="24" /> : <img src="/logo.svg" alt="Company logo" width="24" height="24" />}
    </Panel>
  );
}
