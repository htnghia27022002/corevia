interface Props {
    tenant: {
        name: string;
    };
}

/** Placeholder back-office landing page: only the tenant's display name, until ADM-01 replaces it. */
export default function Home({ tenant }: Props) {
    return (
        <div className="flex min-h-screen items-center justify-center bg-white px-6 text-[#1b1b18]">
            <main className="w-full max-w-xl text-center">
                <h1 className="text-3xl font-semibold break-words">{tenant.name}</h1>
            </main>
        </div>
    );
}
