import { useTranslation } from "react-i18next";
import {
  Anchor,
  Badge,
  Breadcrumbs,
  Group,
  Loader,
  Stack,
  Text,
  Title,
} from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, useParams } from "@tanstack/react-router";
import { VORGEHENSWEISEN } from "../../api";
import { useApi } from "../../lib/context";
import { Fehler } from "../../components/Fehler";

export function useVerbundId(): string {
  return useParams({ from: "/verbuende/$id" }).id;
}

export function VerbundLayout() {
  const { t } = useTranslation();
  const id = useVerbundId();
  const api = useApi();
  const {
    data: v,
    isLoading,
    error,
  } = useQuery({
    queryKey: ["verbuende", id],
    queryFn: () => api.getVerbund(id),
  });

  if (isLoading) return <Loader />;
  if (error) return <Fehler error={error} />;
  if (!v) return null;
  return (
    <Stack gap="lg" maw={1400}>
      <Stack gap={4}>
        <Breadcrumbs separatorMargin={6}>
          <Anchor component={Link} to="/verbuende" size="sm">
            {t("Informationsverbünde")}
          </Anchor>
          <Text size="sm">{v.name}</Text>
        </Breadcrumbs>
        <Group gap="sm" align="center">
          <Title order={1} size="h2">
            {v.name}
          </Title>
          <Badge variant="light" size="lg">
            {t(
              VORGEHENSWEISEN.find((x) => x.value === v.vorgehensweise)
                ?.label ?? "",
            )}
          </Badge>
        </Group>
      </Stack>
      <Outlet />
    </Stack>
  );
}
