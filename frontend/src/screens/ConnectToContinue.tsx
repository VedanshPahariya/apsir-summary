import { Wifi } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { useAuth } from "@/lib/auth";

/** Shown when the offline grant expired or the clock was rolled back (BE §5.4). */
export function ConnectToContinue() {
  const { reason, refresh } = useAuth();
  return (
    <div className="flex h-full items-center justify-center bg-muted/40 p-8">
      <Card className="w-full max-w-md">
        <CardHeader>
          <div className="mb-2 flex size-10 items-center justify-center rounded-md bg-primary/10 text-primary">
            <Wifi className="size-5" />
          </div>
          <CardTitle>Connect to continue</CardTitle>
          <CardDescription>{reason || "Connect to the internet once so the server can confirm your access. Your data on this computer is safe."}</CardDescription>
        </CardHeader>
        <CardContent>
          <Button onClick={refresh}>Try again</Button>
        </CardContent>
      </Card>
    </div>
  );
}
