import type { Component } from "solid-js";

type EmptyStateProps = {
  title: string;
  message: string;
};

const EmptyState: Component<EmptyStateProps> = (props) => (
  <div class="rounded-2xl border border-dashed border-line-strong px-6 py-18 text-center text-dim">
    <strong>{props.title}</strong><br />
    <span>{props.message}</span>
  </div>
);

export default EmptyState;
