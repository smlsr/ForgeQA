export function Panel({ title, children }) {
  return (
    <section className="panel" aria-labelledby={`${title}-h`}>
      <h1 id={`${title}-h`}>{title}</h1>
      {children}
    </section>
  );
}
