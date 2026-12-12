import { A } from "@solidjs/router";
import { createEffect, createResource, createSignal, onCleanup, Show, type Component } from "solid-js"
import { moviesApi, type CollectionMovieT } from "../api/movies"
import MovieCard from "./MovieCard"

type Phase = "idle" | "confirming" | "removing" | "failed";

type CollectionMovieCardProps = CollectionMovieT & {
  onRemoved?: (movieId: number) => void;
  progress?: number;
};

const watchedRatio = (progressSeconds: number | undefined, runtimeMinutes: number | undefined) => {
  if (!progressSeconds || !runtimeMinutes) return 0;
  return Math.min(progressSeconds / (runtimeMinutes * 60), 1);
};

const overlayButton =
  "min-h-9 w-full cursor-pointer rounded-lg border px-2 text-[0.8rem] transition-colors pointer-coarse:min-h-11";

const CollectionMovieCard: Component<CollectionMovieCardProps> = (props) => {
  const [movieInfos] = createResource(() => props.movie_id, moviesApi.getMovieInfos);
  const [phase, setPhase] = createSignal<Phase>("idle");

  let root!: HTMLDivElement;
  let trashButton: HTMLButtonElement | undefined;
  let cancelButton: HTMLButtonElement | undefined;

  const ratio = () => watchedRatio(props.progress, movieInfos()?.runtime);
  const asking = () => phase() === "confirming" || phase() === "failed";

  const cancel = () => {
    setPhase("idle");
    trashButton?.focus();
  };

  const remove = async () => {
    setPhase("removing");
    try {
      await moviesApi.removeFromCollection(props.movie_id);
      props.onRemoved?.(props.movie_id);
    } catch {
      setPhase("failed");
    }
  };

  createEffect(() => {
    if (!asking()) return;
    const onPointerDown = (e: PointerEvent) => {
      if (!root.contains(e.target as Node)) setPhase("idle");
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") cancel();
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    onCleanup(() => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    });
  });

  createEffect(() => {
    if (phase() === "confirming") cancelButton?.focus();
  });

  return (
    <div ref={root} class="min-w-0">
      <Show when={!movieInfos.loading && !movieInfos.error}>
        <MovieCard {...movieInfos()!}>
          <A
            class="absolute inset-0 z-10 rounded-[0.875rem] focus-visible:outline-offset-[-0.25rem]"
            href={`/collection/${props.movie_id}`}
            aria-label={movieInfos()!.title}
          />

          <Show when={ratio() > 0}>
            <div
              role="progressbar"
              aria-label="Watched"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={Math.round(ratio() * 100)}
              class="absolute inset-x-0 bottom-0 z-5 h-[0.3125rem] bg-white/20"
            >
              <div class="h-full bg-brand" style={{ width: `${Math.max(ratio(), 0.03) * 100}%` }} />
            </div>
          </Show>

          <button
            ref={trashButton}
            type="button"
            class="absolute top-2 right-2 z-20 grid size-8 cursor-pointer place-items-center rounded-full border border-line-strong bg-[rgb(11_17_24/80%)] text-fog opacity-0 transition-[opacity,color,border-color] duration-200 group-hover:opacity-100 hover:border-danger hover:text-danger focus-visible:opacity-100 pointer-coarse:size-11 pointer-coarse:opacity-100"
            aria-label={`Remove ${movieInfos()!.title} from collection`}
            title="Remove from collection"
            onClick={() => setPhase("confirming")}
          >
            <svg class="size-[1em]" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M3 6h18M8 6V4a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1v2m3 0-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6m5 5v6m4-6v6" />
            </svg>
          </button>

          <Show when={phase() !== "idle"}>
            <div
              role="group"
              aria-label="Remove from collection"
              class="absolute inset-0 z-30 flex flex-col items-center justify-center gap-2 bg-[rgb(11_17_24/90%)] p-3 text-center text-[0.8rem] text-snow"
            >
              <p class="leading-snug break-words" aria-live="polite">
                {phase() === "failed" ? "Couldn't remove it. Try again?" : phase() === "removing" ? "Removing…" : "Remove from collection?"}
              </p>
              <Show when={phase() !== "removing"} fallback={<span class="loading loading-spinner loading-sm text-brand" />}>
                <div class="flex w-full flex-col gap-1.5">
                  <button
                    ref={cancelButton}
                    type="button"
                    class={`${overlayButton} border-line-strong bg-transparent text-fog hover:border-brand hover:text-brand`}
                    onClick={cancel}
                  >
                    Cancel
                  </button>
                  <button
                    type="button"
                    class={`${overlayButton} border-danger-line bg-danger/15 font-bold text-danger hover:bg-danger/25`}
                    onClick={remove}
                  >
                    {phase() === "failed" ? "Retry" : "Remove"}
                  </button>
                </div>
              </Show>
            </div>
          </Show>
        </MovieCard>
      </Show>
    </div>
  )
}

export default CollectionMovieCard
