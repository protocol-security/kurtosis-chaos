def run(plan, args):
    services = args.get("services", [])

    if type(services) != "list":
        fail("Expected 'services' to be a list")

    service_names = []

    for service_config in services:
        name = service_config.get("name")
        image = service_config.get("image")
        ports = service_config.get("ports", {})
        labels = service_config.get("labels", {})

        if not name or type(name) != "string":
            fail("Service 'name' is required and must be a string")
        if not image or type(image) != "string":
            fail("Service 'image' is required and must be a string")
        if type(ports) != "dict":
            fail("Service 'ports' must be a dictionary")
        if type(labels) != "dict":
            fail("Service 'labels' must be a dictionary")

        port_specs = {}
        for port_name, port_number in ports.items():
            if type(port_number) != "int":
                fail("Port number for '{0}' must be an integer".format(port_name))
            port_specs[port_name] = PortSpec(number=port_number, transport_protocol="TCP")

        plan.add_service(
            name=name,
            config=ServiceConfig(
                image=image,
                ports=port_specs,
                labels=labels
            )
        )
        service_names.append(name)

    return {"service_names": service_names}
