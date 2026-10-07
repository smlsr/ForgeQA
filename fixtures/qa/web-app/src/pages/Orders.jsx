import { Panel } from "../components/Panel.jsx";

const orders = [
  { id: "o-1", item: "pen", total: 1.5 },
  { id: "o-2", item: "ink", total: 4 },
];

export function Orders() {
  return (
    <Panel title="Orders">
      <table>
        <caption>Recent orders</caption>
        <thead>
          <tr>
            <th scope="col">Item</th>
            <th scope="col">Total</th>
          </tr>
        </thead>
        <tbody>
          {orders.map((o) => (
            <tr key={o.id}>
              <td>{o.item}</td>
              <td>{o.total.toFixed(2)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Panel>
  );
}
