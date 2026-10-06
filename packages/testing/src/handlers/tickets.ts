import { postTicketsBody, putTicketsByRefBody } from "@forge-qa/contracts/tickets";
import { buildGate, buildTicket } from "../fixtures/tickets";
import { ApiFailure } from "../failure";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { findVisible, pageOf, param } from "./scope";

export function ticketsHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/tickets",
      op: "getTickets",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.tickets) }),
    },
    {
      method: "post",
      path: "/v1/tickets",
      op: "postTickets",
      access: "project",
      status: 201,
      async handle(ctx) {
        const body = await ctx.input(postTicketsBody);
        const ref = body.jiraKey ?? ctx.state.nextId("LOCAL").toUpperCase();
        if (ctx.state.store.tickets.some((t) => t.ref === ref && t.projectId === ctx.projectId)) {
          throw new ApiFailure(409, "conflict", `ticket ${ref} already exists`);
        }
        const ticket = buildTicket({
          ref,
          id: ref,
          projectId: ctx.projectId,
          source: body.source,
          summary: body.markdown?.split("\n")[0]?.replace(/^#\s*/, "") ?? ref,
        });
        ctx.state.store.tickets.push(ticket);
        return { status: 201, body: ticket };
      },
    },
    {
      method: "get",
      path: "/v1/tickets/{ref}/gate",
      op: "getTicketsByRefGate",
      access: "by-id",
      handle: (ctx) => ({ body: buildGate(findVisible(ctx, ctx.state.store.tickets, param(ctx, "ref"), "ticket not found", "ref")) }),
    },
    {
      method: "get",
      path: "/v1/tickets/{ref}",
      op: "getTicketsByRef",
      access: "by-id",
      handle: (ctx) => ({ body: findVisible(ctx, ctx.state.store.tickets, param(ctx, "ref"), "ticket not found", "ref") }),
    },
    {
      method: "put",
      path: "/v1/tickets/{ref}",
      op: "putTicketsByRef",
      access: "by-id",
      async handle(ctx) {
        const ticket = findVisible(ctx, ctx.state.store.tickets, param(ctx, "ref"), "ticket not found", "ref");
        const { why, what, acceptanceCriteria } = await ctx.input(putTicketsByRefBody);
        if (why !== undefined) ticket.why = why;
        if (what !== undefined) ticket.what = what;
        if (acceptanceCriteria !== undefined) ticket.acceptanceCriteria = acceptanceCriteria;
        return { body: ticket };
      },
    },
  ]);
}
