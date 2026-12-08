import { useState, type Dispatch, type SetStateAction } from "react";
import { useMeteringEvents } from "@/shared/hooks/use-metering";
import type { MeteringEventFilters } from "./metering-events-columns";

export function useMeteringEventsTabController() {
  const [filters, setFiltersState] = useState<MeteringEventFilters>({});
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);

  const query = useMeteringEvents({
    eventType: filters.eventType,
    subject: filters.subject || undefined,
    from: filters.timeRange?.[0],
    to: filters.timeRange?.[1],
    page,
    pageSize,
  });

  // Any new filter set describes a different result set; never request an
  // out-of-range page left over from the previous filter.
  const setFilters: Dispatch<SetStateAction<MeteringEventFilters>> = (next) => {
    setPage(1);
    setFiltersState(next);
  };

  return { filters, setFilters, query, page, setPage, pageSize, setPageSize };
}
