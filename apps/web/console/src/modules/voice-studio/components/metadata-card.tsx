import { Button } from "@forge-qa/ui/primitives/button";
import { Card, CardContent, CardHeader, CardTitle } from "@forge-qa/ui/primitives/card";
import { Checkbox } from "@forge-qa/ui/primitives/checkbox";
import { ControlLabel } from "@forge-qa/ui/primitives/label";
import { SelectField } from "@forge-qa/ui/forms/select-field";
import { TextField } from "@forge-qa/ui/forms/text-field";
import { useStore } from "@tanstack/react-form";
import { useState } from "react";
import { useDraft, useDraftStore } from "../model/draft-store";
import type { MetadataForm } from "../model/metadata-form";
import { featureOptions, filterRoutes, languageOptions, routeNeeds, needsRoute as routeIsMissing } from "../model/routes";
import type { VoiceRoute } from "../model/types";
import { CostBadge } from "./chips";
import { Pick } from "./inputs";

export interface MetadataCardProps {
  form: MetadataForm;
  routes: readonly VoiceRoute[];
  onRouteRequest: () => void;
}

const ANY = "any";

/** Name, ACs, languages and the route picker with its feature and language filters. */
export function MetadataCard({ form, routes, onRouteRequest }: MetadataCardProps) {
  const store = useDraftStore();
  const ticked = useDraft((state) => state.features);
  const [featureFilter, setFeatureFilter] = useState(ANY);
  const [languageFilter, setLanguageFilter] = useState(ANY);
  const values = useStore(form.store, (state) => state.values);
  const needs = routeNeeds({ caller: values.callerLanguage, agent: values.agentLanguage }, ticked);
  const missing = routes.length > 0 && routeIsMissing(routes, values.route, needs);
  const filtered = filterRoutes(routes, {
    feature: featureFilter === ANY ? undefined : featureFilter,
    language: languageFilter === ANY ? undefined : languageFilter,
  });
  const offered = filtered.some((route) => route.dest === values.route) || routes.every((route) => route.dest !== values.route) ? filtered : [...filtered, ...routes.filter((route) => route.dest === values.route)];
  const selected = routes.find((route) => route.dest === values.route);
  const features = featureOptions(routes);

  return (
    <Card aria-label="Scenario metadata">
      <CardHeader>
        <CardTitle>Scenario</CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <form.Field name="name">{(field) => <TextField field={field} label="Name" required requiredLabel="(required)" />}</form.Field>
          <form.Field name="acIds">{(field) => <TextField field={field} label="Acceptance criteria" description="Comma-separated ids, for example AC-1, AC-2." />}</form.Field>
          <form.Field name="callerLanguage">{(field) => <TextField field={field} label="Caller language" placeholder="es-MX" />}</form.Field>
          <form.Field name="agentLanguage">{(field) => <TextField field={field} label="Agent language" placeholder="en-US" />}</form.Field>
        </div>

        <fieldset className="flex flex-col gap-2 rounded-md border border-border p-3">
          <legend className="px-1 text-[13px] font-medium">Route</legend>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <div className="flex flex-col gap-1">
              <span className="text-[12px] text-muted-foreground">Filter by feature</span>
              <Pick label="Filter routes by feature" value={featureFilter} options={[{ value: ANY, label: "Any feature" }, ...features.map((value) => ({ value, label: value }))]} onChange={(value) => setFeatureFilter(value === "" ? ANY : value)} />
            </div>
            <div className="flex flex-col gap-1">
              <span className="text-[12px] text-muted-foreground">Filter by language</span>
              <Pick label="Filter routes by language" value={languageFilter} options={[{ value: ANY, label: "Any language" }, ...languageOptions(routes).map((value) => ({ value, label: value }))]} onChange={(value) => setLanguageFilter(value === "" ? ANY : value)} />
            </div>
          </div>
          <form.Field name="route">
            {(field) => (
              <SelectField
                field={field}
                label="Route"
                required
                requiredLabel="(required)"
                placeholder="Choose a route"
                options={offered.map((route) => ({ value: route.dest, label: `${route.dest} · ${route.costClass} cost` }))}
              />
            )}
          </form.Field>
          {selected === undefined ? null : (
            <p className="flex flex-wrap items-center gap-2 text-[12px] text-muted-foreground">
              <CostBadge costClass={selected.costClass} />
              <span>features: {selected.features.join(", ") || "none"}</span>
              <span>languages: {selected.languages.join(", ") || "none"}</span>
            </p>
          )}
          {features.length === 0 ? null : (
            <div role="group" aria-label="Features the scenario needs" className="flex flex-wrap gap-x-4 gap-y-1">
              {features.map((feature) => (
                <ControlLabel key={feature}>
                  <Checkbox checked={ticked.includes(feature)} onCheckedChange={() => store.getState().toggleFeature(feature)} />
                  {feature}
                </ControlLabel>
              ))}
            </div>
          )}
          {missing ? (
            <div role="alert" data-state="needs-route" className="flex flex-wrap items-center gap-2 border-l-2 border-risk bg-muted px-2 py-1.5 text-[13px]">
              <span>
                No route provides {needs.features.length > 0 ? `features ${needs.features.join(", ")}` : "this scenario"}
                {needs.languages.length > 0 ? ` in ${needs.languages.join(", ")}` : ""}. Save the scenario and send a route request.
              </span>
              <Button variant="outline" size="sm" onClick={onRouteRequest}>
                Route request…
              </Button>
            </div>
          ) : null}
        </fieldset>
      </CardContent>
    </Card>
  );
}
