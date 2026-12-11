import { useTranslation } from "react-i18next";
import {
  Alert,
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
import { NurLesenContext, useApi } from "../../lib/context";
import { IconEye, IconLock } from "@tabler/icons-react";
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
          {v.zugriffBeschraenkt && (
            <Badge
              variant="outline"
              color="gray"
              size="lg"
              leftSection={<IconLock size={12} />}
              title={t("Nur freigegebene Personen sehen diesen Verbund")}
            >
              {t("beschränkt")}
            </Badge>
          )}
        </Group>
        {v.meinZugriff === "lesen" && (
          <Alert color="gray" icon={<IconEye size={18} />} py="xs">
            {t("Du hast für diesen Informationsverbund nur Lesezugriff.")}
          </Alert>
        )}
      </Stack>
      <NurLesenContext.Provider value={v.meinZugriff === "lesen"}>
        <Outlet />
      </NurLesenContext.Provider>
    </Stack>
  );
}
