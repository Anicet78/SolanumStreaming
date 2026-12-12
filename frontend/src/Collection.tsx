import { moviesApi } from "./api/movies";
import { createMemo, createResource, For, Show } from "solid-js";
import CollectionMovieCard from "./components/CollectionMovieCard";
import EmptyState from "./components/EmptyState";
import MovieGrid from "./components/MovieGrid";
import Page from "./components/Page";
import PageHeading from "./components/PageHeading";

const Collection = () => {
  const [results, { mutate }] = createResource(moviesApi.getCollection);

  const sortedMovies = createMemo(() =>
    [...(results() ?? [])].sort((a, b) => new Date(b.last_watched).getTime() - new Date(a.last_watched).getTime())
  );

  const removeFromList = (movieId: number) =>
    mutate((list) => list?.filter((movie) => movie.movie_id !== movieId));

  return (
    <Page>
      <PageHeading eyebrow="Your library" title="Collection" subtitle="The movies you saved, sorted by your latest activity." />
      <Show when={results.state === "ready" && sortedMovies().length === 0}>
        <EmptyState title="Your collection is empty" message="Movies you add from Discover will show up here." />
      </Show>
      <MovieGrid>
        <For each={sortedMovies()}>
          {(movie) => <CollectionMovieCard {...movie} onRemoved={removeFromList} />}
        </For>
      </MovieGrid>
    </Page>
  );
};

export default Collection
